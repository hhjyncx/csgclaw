# 10 sandbox / browser / localstore / processgroup / agentmemory —— 基础设施

> 覆盖 `internal/sandbox` 及 6 个子包、`browser`、`localstore`、`processgroup`、`utils`、`apitypes`、`apiclient`、`agentmemory`、`conversationresource`、`resourcequery`、`agentmanager`、`desktop`、`version` 等，约 **12.6k 行**。

## 1. sandbox 抽象与三种 provider

```go
Provider { Name, Open(homeDir), ListImages }          // sandbox.go:43
Runtime  { Create, Get, Remove, Close }
Instance { Start, Stop, Info, Run, Close }            // 10 种状态
哨兵：ErrNotFound / ErrUnavailable / ErrBusy
```

| Provider | 形态 | 现状 |
|---|---|---|
| **dockercli** | 本地容器 | **默认**（`config/sandbox_provider_default.go`）；`CheckAvailability` 跑 `docker info`，能区分"装了没启动" |
| **csghub** | 远程 K8s 沙箱 | Create 冲突改 Apply；**靠 GET 轮询**（注释：生命周期响应状态可能陈旧）；ready 5min / poll 3s |
| **boxlitecli** | 本地容器 | **已退役**，仅保留 `CheckHomeStopped(provider.go:251)` 供迁移清点旧 home；Windows 上报 "deprecated, switch to docker" |

- `sandboxproviders`：init 注册 + `deferredAvailabilityProvider`，把 CLI 检查推迟到**首次真正开沙箱**（启动更快）。
- `sandboxtest`：内存 fake，兼作调用轨迹记录（测试断言"调了几次 Create"）。
- **csghub 的 Run 限制**：走网关 `StreamExecute`，**拿不到退出码——正常结束恒为 ExitCode 0**，仅靠 `ERROR:` 前缀行判失败；明确拒绝 force/timeout。超时 60s（exec 30min / batch 2min）。

## 2. browser（go-rod，1.3k 行）

- headless Chromium，**Agent 与聊天 UI 共用**；每会话 incognito、上限 32 个会话、空闲 30min 回收、固定 1280×800。
- 能力：`open` / `act`（navigate/click/fill/select/key/pointer/scroll）+ 无障碍树快照 + 截图 → **抓取 + 人机共享操作**，不是登录自动化。
- 用户接管：`X-CSGClaw-Browser-Control` token（30s、需同帧 revision）防并发抢占。
- 出网：本地 CONNECT 代理**逐 IP 校验**，私网需 `CSGCLAW_BROWSER_ALLOW_PRIVATE_NETWORK`。
- 与 `auth`/`scion` **无代码耦合**（scion 登录走 connector，不走浏览器）。

## 3. localstore（748 行）

- `state.json` 按 section 读写：`ReadSection/WriteSection/UpdateObjectSection`；每次写恒置 `version=1`。
- 原子写：tmp → `Sync` → `Rename`。
- **锁是进程内 `sync.Mutex`，不是跨进程文件锁**——多进程同时跑 csgclaw（例如 CLI + serve）会丢更新。
- 旧布局探测 `DetectOutdatedStore` + `ResetOutdatedStore`（journal + 兄弟目录 + notice）+ `CreateSiblingBackup`。

## 4. processgroup（Windows 关键）

- **unix**：`Setpgid`；`Stop` 杀 `-pid` 整组；`Alive` 过滤 `ps stat` 首字母 `Z`（僵尸不算活）；force 后 5s 轮询。
- **Windows**：`CreateJobObject` + `KILL_ON_JOB_CLOSE` + `CREATE_SUSPENDED`，**先挂 Job 再逐线程 `ResumeThread`**，防子进程在挂载前逃逸；`Alive` 读 `JobObjectBasicAccountingInformation.ActiveProcesses`；无 job 时回退 `taskkill /PID /T /F`（先探活避免超时）。

这段代码是 Codex/DSH 子进程在 Windows 上能可靠清理的前提（Codex 会 spawn 自己的子进程树）。

## 5. agentmemory（1.5k 行）

- 布局：`<root>/<AgentID>/memory/<UserID>/{state.json, MEMORY.md}`。
- 三种 kind：`preference` / `convention` / `fact`；文档 64KB、召回上下文 8KB。
- 召回：全文优先；超限时按中日韩**二字分词**计命中，权重 = 命中数 > preference > 新近；长条目截 512B + `[excerpt]` + 命中附近。
- 写入：`Enqueue` 校验 ticket 的 policy/lifetime/writeEpoch；receipt 幂等；队列 8、10min 超时；Worker 每秒 tick、单 scope 串行。
- 启动 `recover`：清残余 tmp 并重建投影。
- 与 Engine：`engine.SetMemory(store)`；Worker 复用 `IM.MemoryHistory` + `LLM.ExtractAgentMemory`（走同一个 streaming Responses 入口，因此记忆提取也会产生 token 计费）。

## 6. 其余包一句话

| 包 | 职责 |
|---|---|
| `apitypes` | 跨层 HTTP DTO（im 的 alias 源） |
| `apiclient` | 远端 REST 客户端（带 `X-CSGClaw-Deletion-Confirmation`） |
| `conversationresource` | 会话可用 skill/connector/kb 列举与引用校验（仅 codex/dsh，MaxReferences=16） |
| `resourcequery` | 确定性分页/游标选择：子序列匹配 + sha256 revision 防列表漂移 |
| `agentmanager` | 仅 `EnsureManager`；`GitHubPRReviewWorkflow.Run` 直接返回未实现 |
| `desktop` | Electron 握手 v1（token ≥256bit，baseURL 必须 127.0.0.1） |
| `version` | ldflags 注入的 Version/Commit/BuildTime |
| `utils/filebrowse` | `os.OpenRoot` 受限 FS + 逐段 Lstat 拒软链 + unix `O_NONBLOCK`；ZIP 有 maxBytes 上限 |
| `taskconfig` / `taskmeta` | 会话选择；向 metadata 塞 `task_id`/`task_attempt` |

## 7. 风险

1. **csghub `Run` 恒返回 0**：命令失败不可感知（只能看输出前缀），是远程沙箱最大的正确性隐患。
2. `localstore` 仅进程内锁：CLI 与 serve 同时运行会丢更新。
3. `boxlitecli` 已退役仍注册，只有 Windows 才主动报错——其他平台会静默走废弃路径。
4. `WithCallerAgentID` 原地修改 receiver（同类方法却是拷贝），易出别名 bug。
5. `agentmemory` 损坏 scope 静默跳过，故障不可见（应加诊断计数）。
6. 浏览器私网放行只靠一个环境变量，误开即 SSRF 面。
