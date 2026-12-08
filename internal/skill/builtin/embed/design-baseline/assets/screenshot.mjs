// Capture a local page at exact viewport sizes through Chrome DevTools Protocol.
//
// Usage:
//   node screenshot.mjs --url file:///C:/path/index.html --out C:/path/artifacts \
//        --sizes 1440x900,768x900,390x844 --browser "C:/.../msedge.exe"
//
// Why CDP instead of `--window-size`: headless Chromium on Windows enforces a
// minimum window width (~520 CSS px), so `--window-size=390,844` silently
// renders at ~490 px and crops the screenshot to 390 px. That produces false
// "overflow" findings. Emulation.setDeviceMetricsOverride sets a truly 390 px
// viewport, which is what the gate needs to verify mobile layouts.

import { spawn } from "node:child_process";
import { existsSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

function parseArgs(argv) {
  const args = {};
  for (let i = 0; i < argv.length; i += 1) {
    const key = argv[i];
    if (!key.startsWith("--")) continue;
    args[key.slice(2)] = argv[i + 1];
    i += 1;
  }
  return args;
}

function fail(message) {
  process.stderr.write(`screenshot: ${message}\n`);
  process.exit(1);
}

const args = parseArgs(process.argv.slice(2));
const url = args.url;
const outDir = args.out;
const sizesRaw = args.sizes || "1440x900,768x900,390x844";
const browser = args.browser;
const settleMs = Number(args.settle || 350);
const debug = (msg) => process.stderr.write(`[shot] ${msg}\n`);
setTimeout(() => {
  process.stderr.write("[shot] watchdog timeout\n");
  process.exit(3);
}, Number(args.timeout || 60000)).unref();
if (!url || !outDir || !browser) fail("missing --url / --out / --browser");
if (!existsSync(browser)) fail(`browser not found: ${browser}`);

const sizes = sizesRaw
  .split(",")
  .map((entry) => entry.trim())
  .filter(Boolean)
  .map((entry) => {
    const [width, height] = entry.split("x").map(Number);
    if (!width || !height) fail(`bad size: ${entry}`);
    return { width, height, name: String(width) };
  });

const profile = mkdtempSync(join(tmpdir(), "design-gate-"));
const portFile = join(profile, "DevToolsActivePort");

const child = spawn(
  browser,
  [
    "--headless=new",
    "--disable-gpu",
    "--no-first-run",
    "--no-default-browser-check",
    "--disable-extensions",
    "--hide-scrollbars",
    "--remote-debugging-port=0",
    `--user-data-dir=${profile}`,
    "about:blank",
  ],
  { stdio: "ignore" },
);

child.on("exit", (code) => {
  if (code !== 0 && code !== null) fail(`browser exited early (code ${code})`);
});

async function waitForPort(timeoutMs = 20000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (existsSync(portFile)) {
      const text = readFileSync(portFile, "utf8").trim().split(/\r?\n/);
      const port = Number(text[0]);
      if (port > 0) return port;
    }
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  fail("devtools port did not appear");
}

const port = await waitForPort();
debug(`port ${port}`);
const version = await (await fetch(`http://127.0.0.1:${port}/json/version`)).json();
debug("version ok");
const socket = new WebSocket(version.webSocketDebuggerUrl);
await new Promise((resolve, reject) => {
  socket.addEventListener("open", resolve, { once: true });
  socket.addEventListener("error", reject, { once: true });
});

debug("socket open");
let nextId = 1;
const pending = new Map();
const listeners = new Set();

socket.addEventListener("message", (event) => {
  const message = JSON.parse(String(event.data));
  if (message.id && pending.has(message.id)) {
    const { resolve, reject } = pending.get(message.id);
    pending.delete(message.id);
    if (message.error) reject(new Error(`${message.error.message} (${message.error.code})`));
    else resolve(message.result);
    return;
  }
  for (const listener of listeners) listener(message);
});

function send(method, params = {}, sessionId) {
  const id = nextId++;
  const message = { id, method, params };
  if (sessionId) message.sessionId = sessionId;
  socket.send(JSON.stringify(message));
  return new Promise((resolve, reject) => pending.set(id, { resolve, reject }));
}

function once(method, timeoutMs = 15000) {
  return new Promise((resolve) => {
    const timer = setTimeout(() => {
      listeners.delete(listener);
      resolve(null);
    }, timeoutMs);
    const listener = (message) => {
      if (message.method !== method) return;
      clearTimeout(timer);
      listeners.delete(listener);
      resolve(message.params);
    };
    listeners.add(listener);
  });
}

const { targetId } = await send("Target.createTarget", { url: "about:blank" });
debug(`target ${targetId}`);
const { sessionId } = await send("Target.attachToTarget", { targetId, flatten: true });
debug(`session ${sessionId}`);
await send("Page.enable", {}, sessionId);
await send("Runtime.enable", {}, sessionId);

for (const { width, height, name } of sizes) {
  await send(
    "Emulation.setDeviceMetricsOverride",
    { width, height, deviceScaleFactor: 1, mobile: false },
    sessionId,
  );
  debug(`capture ${name}`);
  const loaded = once("Page.loadEventFired");
  await send("Page.navigate", { url }, sessionId);
  const loadEvent = await loaded;
  debug(`loaded ${name}: ${loadEvent ? "event" : "timeout"}`);
  // Let fonts, images and CSS transitions settle before capturing.
  await send(
    "Runtime.evaluate",
    {
      expression: "document.fonts && document.fonts.ready ? document.fonts.ready : null",
      awaitPromise: true,
    },
    sessionId,
  );
  await new Promise((resolve) => setTimeout(resolve, settleMs));
  const shot = await send(
    "Page.captureScreenshot",
    { format: "png", captureBeyondViewport: false },
    sessionId,
  );
  const file = join(outDir, `${name}.png`);
  writeFileSync(file, Buffer.from(shot.data, "base64"));
  process.stdout.write(`${file}\n`);
}

// Browser.close does not answer on this socket; fire it and exit.
send("Browser.close").catch(() => {});
socket.close();
child.kill();
process.exit(0);
