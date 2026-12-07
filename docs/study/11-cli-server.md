# 11 CLI / server / 入口 —— 进程装配与命令面

> 覆盖 `internal/server`(5 文件 1,093)、`internal/app`(118) + `app/channelwiring`(74) + `app/runtimewiring`(127)、`cmd/*`(697)、`cli` 根(454)、`cli/serve`(2,337) 及 20 个命令包（约 8.5k 行）。约 **11.5k 行**。

## 1. internal/server —— HTTP 服务器装配

- `http.go:34 Options` 汇总约 **40 个服务指针**；`http.go:78 newHandler` 逐项 `Set*` 注入 `api.Handler`（participant/hub/mcp/team/agentTask/scheduledTask/connectors/runtime/upgrade/engine/sessionBindings…）。
- `http.go:111 Run`：主流程；`http.go:340 newHTTPServer` 设 5s `ReadHeaderTimeout` + accessLog。
- **静态 UI**：`ui.go:10` → `webui.Handler()`（`web/ui.go:12` 的 `//go:embed all:static-dist`）；`http.go:194` 用 `/*` 兜底，但 `/api/*` 未匹配时返回 404 而不回退到 UI（避免 SPA fallback 吞掉 API 404）。
- **优雅关闭（`http.go:265-282`）**：`BeforeShutdown`(35s) → `cancelStreams()` → 每个端点 `Shutdown(5s)` → `ErrServerClosed` 归一为 nil → `RuntimeCloser.Close()`（`:335`）。顺序保证 SSE 先断、子进程后杀。
- desktop 双监听安全：`desktop_security.go:29/:73`，CSP 哈希硬编码在 `:27`。
- diagnostics 接入：`accesslog.go:49` 用 `diagnostics.WithRequestLogScope` 包请求；`:237` 终端着色仅在无 journal 时启用；`cli/serve/serve.go:623-625` 建 LogJournal 并替换 slog handler；`diagnostics/files.go:26 CaptureTextFile`。

## 2. internal/app 与两个 wiring 包

- `app/instance_lock.go:19 AcquireInstanceLock`：锁 `config.DefaultDir()/runtime.lock`，写 PID；忙时报 `ErrAlreadyRunning`；unix 用 flock，windows 用 `LockFileEx`。**这是"同一配置目录只允许一个 serve"的唯一强制点**（localstore 自身只有进程内锁）。
- `app/runtimewiring`：`WithCodexRuntime` / `WithDSHRuntime` 返回 `agent.ControllerOption`，内部用 `s.RuntimeHost()` 回注 `ResolveAgent/ResolveRoomProfile/MaterializeMCPServers`，最后 `agent.WithRuntime`。注入顺序（`cli/serve/serve.go:1366-1368`）：Codex → DSH → bootstrap 模板 → `agent.NewControllerWithLLM`。
- `app/channelwiring`：`WireNotificationParticipantPull` 启 pull supervisor 并返回 `APIDeliver`；`serve.go:947` 在 `OnReady` 里 `handler.SetNotificationDeliver`（通知通道就绪后才允许拉取）。

## 3. cmd 三个入口

| 入口 | 作用 |
|---|---|
| `cmd/csgclaw` | 主 CLI：SIGINT/SIGTERM → ctx 取消 → `cli.New().Execute` |
| `cmd/csgclaw-cli` | 精简远程 CLI：只注册 csgclawcli 命令集（无 serve/upgrade/model/relay） |
| `cmd/csgclaw-desktop-update-helper` | 桌面更新协调器：`--parent-pid/--installer/--root-executable/--ready-file/--log-file` → 写 ready → 等父进程退出(60s) → 跑安装器 → 重启；Windows 下探测已存在窗口避免重复实例；退出码 2–8 分级 |

## 4. CLI 架构

- `App{stdin, stdout, stderr, httpClient, commands, order}`（`cli/app.go:39`）；`New()` → `registerDefaultCommands(:79)`；`AddCommand(:67)` 同名覆盖。
- 全局 flag：`--endpoint`、`--token`、`-o|--output`、`--config`、`-V`；`defaultOutput` 在非 TTY 时自动 json，`serve/stop/agent logs` 强制 table。
- `command` 包：`Command` 只有 `Name/Summary/Run`；`Context.NewFlagSet` 统一 usage；`ParseFlexible` 允许 flag 与位置参数混排；输出统一 `NormalizeOutput(table|json)` + `RenderAction/Render*Table`；`AddDeletionConfirmation` 强制确认（删房间/删 Agent 等危险操作）。

子命令：`agent`（管理 Agent）、`apps`（Agent 的 Apps）、`cloud`（云 Agent）、`completion`（shell 补全生成）、`connectorpackage`（隐藏：准备内置连接器包）、`member`、`message`、`model`（模型供应商/预设）、`participant`（别名 `pt`）、`relay`（发布/调用）、`room`、`scheduledtask`、`skill`（ClawHub）、`task`（跨 room/team/agent）、`team`、`template`、`upgrade`、`user`。

## 5. cli/serve —— 三种启动

**前台**（`serve`）：

```
实例锁 → 日志 → localstore 重置/迁移 → bootstrap → loadConfig
→ prepareRuntimeListener（端口 ::0 预解析）→ 建 IM/Feishu/agent
→ startServer（CLIProxy、provider 刷新、5 组服务并行初始化、RunServer 注入依赖、OnListening/OnReady）
```

**后台**（`-d`）：释放实例锁后 fork 自身 `_serve --pid … --config …`，输出重定向 `server.log`，5s 内轮询 `/healthz`，失败 kill 并提示日志；PID 默认 `<config dir>/server.pid`。

**desktop**（`_desktop-serve`）：stdin 读 bootstrap（session token / instance id），开 renderer + sandbox 双 loopback，stdout 回 ready 消息，`Quiet` 不打印。

`stop`：读 pid 发信号；进程已逝则删 stale pid。`_restart`：`upgrade.RestartDaemonFromExecutable`，未运行则提示手动重启并记录状态。

开关：`--no-browser`（默认，避免抢焦点）、`--browser`、`--no-auth-detect`（置 `CSGCLAW_CLIPROXY_AUTO_LOGIN=0`）、`--log-level`、`--log`、`--pid`。

## 6. 风险

1. `serve.go` **1805 行**，全部依赖注入挤在 `startServer`，漏改一处就是 nil panic 或功能静默缺失。
2. 包级 `var` 函数钩子（`RunServer`/`OpenBrowser` 等）可被改写：测试方便，生产误用会替换真实实现。
3. 桌面安全依赖硬编码 CSP 哈希——改 `index.html` 即失效（需同步更新哈希）。
4. 后台启动只等 5s 健康检查，慢机器可能误判并 kill 自己。
5. `server.pid` 无进程身份校验（无 start time/exe 校验），PID 复用会误杀无关进程。
6. `--no-auth-detect` 与 cliproxy 自动登录的交互对用户不透明（文档需说明）。
