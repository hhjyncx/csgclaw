# 16 桌面端（Electron）—— 把 Go 后端包成桌面应用

> 范围：`desktop/`（86 文件；`src` 约 3.9k 行 TS + 测试，`forge.config.ts`、`resources/`、`desktop/scripts/`）。前端 UI 不在 Electron 内——主窗口直接加载 Go sidecar 的 `http://127.0.0.1:18080/`。

## 1. 进程架构

```
Electron main (src/main)
  ├─ preload (src/preload)  ── exposeInMainWorld("csgclawDesktop", 冻结 bridge)
  └─ BrowserWindow ──→ 加载 http://127.0.0.1:18080/ （Go 内嵌 Web UI）
                         所属 Worker：Go 子进程 `csgclaw _desktop-serve`
```

- `main.ts` 启动序：`app.enableSandbox()` → 日志 → `crashReporter.start({uploadToServer:false})` → `electron-squirrel-startup` 短路 → `requestSingleInstanceLock()`（失败即退出）→ `whenReady` → `AppLifecycle.start()`；失败 `dialog.showErrorBox` + `app.exit(1)`。
- 窗口：1440×920（min 980×680）、`titleBarStyle:"hidden"`、Windows 上 `titleBarOverlay` 48px、分区 `persist:csgclaw-desktop`、`ready-to-show` 后显示；**关闭 = 隐藏到托盘**，`window-all-closed` 空实现；`second-instance`/`activate` → `show()`。
- 无自定义协议/深链（全仓无 `setAsDefaultProtocolClient`）。

## 2. 与 Go 后端的契约（最容易踩的地方）

| 环节 | 细节 |
| --- | --- |
| 定位后端 | 打包 `Resources/backend/csgclaw/bin/csgclaw`；开发态 `../bin` 或 `out/input/{goos}-{goarch}/backend/...`；`CSGCLAW_DESKTOP_BACKEND` 覆盖；`realpath` 后上两级为 root |
| 启动 | `spawn(exe, ["_desktop-serve"(,"--config")], {stdio:pipe, windowsHide:true})`；env 由 `childEnvironment` 重建（登录 shell/PowerShell 抓 PATH/Docker/代理，`bin` 优先） |
| bootstrap | stdin 首行 `{type:"csgclaw.desktop.bootstrap", protocol_version:1, instance_id:uuid, session_token:base64url(32B), wait_for_renderer:true}` |
| ready | stdout 逐行解析；非 `{` 开头当诊断文本跳过；必须匹配 type/protocol/instance_id/pid/distribution:"electron"/version，且 `base_url` **严格** `http://127.0.0.1:port`（无 userinfo/path/query）；打包态要求 desktop 与 backend 版本**完全相等** |
| 双 loopback | 都由 Go 开：renderer 固定 `127.0.0.1:18080`，sandbox 监听 `0.0.0.0:0` 给 Agent runtime；Electron 只拿 renderer URL |
| 鉴权注入 | `onBeforeSendHeaders` 对同 origin **先删 `authorization` 再注入** `Bearer <session_token>` |
| renderer-ready | 渲染进程调 `notifyRendererReady`（只放行一次）→ stdin 回写 `{"type":"csgclaw.desktop.renderer-ready"}` |
| 主题 | `setThemeSource(system\|light\|dark)` → `nativeTheme.themeSource` + 150ms 防抖写 `userData/desktop-theme-source.json`（默认 dark），并切 dock/taskbar/tray 图标 |
| 退出 | `before-quit` 先 `preventDefault` → 中英确认框 → `cleanup()` → 销毁窗口/托盘 → `supervisor.stop()`：stdin shutdown → 45s 宽限 → SIGTERM 2s → SIGKILL；非预期退出 `state=crashed` 弹 Retry/Open Logs/Quit |
| 日志 | `logs/main.log` 2MB、`backend.log` 20MB，各留一份；ready 超时 5min，启动重试 3 次（250/500/1000ms） |

## 3. 自动更新（不用 electron-updater）

用 Electron 内置 `autoUpdater`（Win Squirrel / mac Squirrel.Mac）+ 自研 `DesktopUpdater`：

- 启动 5s 后检查，之后每 1h；
- 读 `Resources/desktop-update.json` 的 `channels_base_url`，拼 `{channel}/downloads.json` 与 `{channel}/updates/{platform}/{arch}`；
- 状态机：idle / checking / available / downloading / downloaded / not-available / error / unsupported。

> 对应 Go 侧 `cmd/csgclaw-desktop-update-helper`（写 ready 文件、等父进程退出、跑安装器、重启），两者是同一个更新协议的两端。

## 4. preload IPC（15 invoke + 4 push）

全部 `assertSender`（sender + mainFrame + origin 三重校验）：

- 窗口：`getWindowState`、`setWindowChromeAppearance`、`showWindow`；push `windowState`
- 更新：`checkForUpdates`、`installDownloadedUpdate`、`setUpdateChannel`；push `updateStatus`
- 侧车/诊断：`getRuntimeInfo`、`restartSidecar`、`notifyRendererReady`、`restoreFocusAfterDialog`（仅 win32）
- 通知：`showTurnNotification`；push `turnNotificationClick`（同输入去重、上限 128 条）
- 系统：`openOAuth`、`setLocale`、`setThemeSource`
- 内嵌浏览器：`browserCommand`（navigate/sync/reload/back/forward/close/previewHTML/releaseHTML）；push `browserState`
- 剪贴板无专属 IPC：仅放行 `clipboard-sanitized-write` 权限；日志经对话框/菜单打开目录。

## 5. 安全模型

- 主窗口：`contextIsolation:true`、`sandbox:true`、`nodeIntegration(+worker/subframe):false`、`webviewTag:false`、`webSecurity:true`；devTools 需 `CSGCLAW_DESKTOP_DEVTOOLS=1`。
- 导航：仅同 origin http 放行，其余 http(s) → `shell.openExternal` + `preventDefault`；`setWindowOpenHandler` 恒 deny；`will-attach-webview` deny。
- 权限：仅 notifications / clipboard-sanitized-write / fullscreen 且 origin 匹配。
- **CSP 不在 Electron**：由 Go `internal/server/desktop_security.go` 注入（哈希硬编码，改 `index.html` 内联脚本空白就会失效）。
- 内嵌浏览器：独立 session、无 preload/Node/IPC、权限全 deny、按源文件哈希内存分区；`HTMLPreviewServer` 随机端口 + Host 校验 + `no-store`/`nosniff`；下载需用户手势；OAuth 外链白名单，自定义 GitLab/OpenCSG 域首次弹窗确认。

## 6. 打包（Forge）

- Maker：Squirrel（`name:"csgclaw_desktop"`，setupExe 含版本+arch）、MSIX（Store 渠道，需 3 个 env，minOS 10.0.17763）、ZIP（仅 mac，带 `macUpdateManifestBaseUrl`）、DMG(ULFO)、DEB。
- macOS：hardenedRuntime + `resources/entitlements/macos.plist`（仅 allow-jit）；无公证凭据时 ad-hoc `"-"` + adhoc plist（+disable-library-validation、timestamp none），有 `APPLE_ID/PASSWORD/TEAM_ID` 才 notarize。
- Windows：可选 signTool/证书。`extraResource`：backend、desktop-update.json、mark svg、dock png、taskbar ico、csgclaw.ico、update-helper.exe。
- Fuses：关 RunAsNode/NodeCliInspect、开 asar 完整性、OnlyLoadAppFromAsar、Cookie 加密；版本由 `CSGCLAW_DESKTOP_VERSION` 经 `hooks.readPackageJson` 注入。

## 7. 坑

1. preload 在 `sandbox:true` 下不能 require 本地模块——IPC 通道常量必须内联成单文件。
2. renderer 端口写死 18080：被占用则 sidecar 起不来（重试 3 次后弹恢复框）。
3. 打包态 desktop 与 backend 版本必须完全相等，只有 dev 跳过校验。
4. Windows AUMID `com.squirrel.csgclaw_desktop.CSGClaw` 与 Squirrel name 强耦合，改包名即丢任务栏图标/通知。
5. `before-quit` 必须先 `preventDefault` 再异步关停，否则留孤儿 sidecar。
6. `pnpm test` 手工枚举 26 个 `dist/*.test.js`，新增测试不会自动执行。
