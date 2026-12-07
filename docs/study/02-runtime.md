# 02 internal/runtime —— 运行时概览、Codex、DSH

> 覆盖：`internal/runtime` 顶层（13 文件 875 行）+ `runtime/codex`（55 文件 15,812 行）+ `runtime/dsh`（24 文件 4,608 行）+ 子包 instructions/workspace/extensionstate/conversationconfig + runtimecatalog/runtimeassets/dshcli/codexcli/cliproxy。约 **26k 行**。

## 1. 基座抽象（internal/runtime/runtime.go）

适配器契约只有 ~200 行，但决定了所有执行器如何被装配：

```go
type Runtime interface {          // runtime.go:30
    Kind() string
    Layout(spec Spec) Layout      // WorkspaceRoot/SkillsRoot/InstructionsPath/HostLogPaths
    New(ctx, spec Spec) (Handle, error)
    Start/Stop/Delete/State/Info  // 进程与生命周期
}
type Handle interface { ... }     // :71
type Info struct{ ... }           // :76
```

- 没有全局注册表：装配在 `internal/app/runtimewiring/{dsh,codex}.go` 把 `Runtime` 注册进 `agentengine/registry`（`registry.go:21 Register`、`:40 Seal`、`:48 Get`）。**缺适配器直接报错，不 fallback**。
- 会话边界在 `contract/runtime.go:7`：`RuntimeConversation{Run, Reset, Resolve}`、`ConversationProvider.Conversation(runtimeID) (:15)`。
- 扩展挂载点 `extension.go:63 Preparer`、`:69 Host`、`:83 Driver`：让 runtime 感知"本次投影了哪些技能/MCP/记忆扩展"。
- 子包：
  - `instructions/renderer.go:56/70`：渲染 AGENTS.md 的托管块（身份、资源选择、环境说明）。
  - `workspace/workspace.go:21/44` + `input.go:13`：模板 overlay 与**受限输入读取**（把用户附件复制进工作区，`os.Root` 校验）。
  - `extensionstate/store.go:27/194`：代际目录 `generation-*` + manifest + 墓碑的**原子激活**，支持失败策略。
  - `conversationconfig/adapter.go:12` + `legacy.go:14`：会话配置更新的串行协调器与旧格式迁移。

## 2. Codex 适配器（15.8k 行，55 文件）

### 2.1 形态

每个 RuntimeID = 一个 `codex app-server` 子进程（stdio JSON-RPC），启动命令见 `internal/codexcli/command.go:13`：`codex app-server --disable plugins --listen stdio://`（参数拼装在 `bundled.go:115`）。CLI 版本固定 **0.167.1**（`scripts/codex-cli-version.txt`），且 `bundled.go:21` 只认可执行文件旁的 `bin/` 私有副本，**绝不查 PATH**——避免用到用户机器上版本不一致的 codex。

### 2.2 文件分组

| 组 | 文件 | 职责 |
|---|---|---|
| 运行时装配/模型探测 | `runtime*.go`、`config_controller`、`turn_model.go` | New/Start/Stop、Settings 比对、模型能力探测 |
| 进程与 RPC | `appserver_manager.go`、`appserver_client.go`、`appserver_protocol.go` | 进程编排、pending 表、协议类型 |
| 事件转换 | `appserver_events.go`、`session_events.go`、`event_sink.go` | 通知 → `contract.TurnEvent`，多订阅者广播 |
| Turn 适配 | `conversation_adapter.go`、`conversation_text.go`、`conversation_configuration.go`、`context_*` | Run/Reset/Resolve、输入准备、上下文窗口 |
| 压缩/记忆/steer | `compaction.go`、`quiet_turn.go`、`memory_checkpoint.go`、`turn_updates.go` | 压缩线程、静默轮询、fork 记忆、turn/steer |
| 配置投影 | `runtime_config.go`、`skills.go`、`skill_config_edit.go`、`extensions.go`、`agent_mcp.go` | 把 Agent 配置写成 config.toml 片段 |
| 授权/提问 | `permission_broker.go`、`user_input_broker.go`、`activity_decider.go` | server request → InteractionRequest |
| 平台 | `platform_file.go`、`workspace_image.go`、`structured_output*.go`、`telemetry.go`、`logs.go`、`process_*.go`、`recreate_state.go` | 文件发布、镜像、结构化输出、遥测、日志、进程树 |

### 2.3 协议清单（我方调用 → 用途 → 位置）

`initialize(:911)`/`initialized(:925)` 握手；`thread/start(:974)`、`thread/resume(:986)`、`thread/read(turn_model.go:151)`、`thread/turns/list(quiet_turn.go:65)`、`thread/fork(memory_checkpoint.go:48)`、`thread/delete(:158)`；`thread/compact/start(compaction.go:135)`；`turn/start(:465)`、`turn/interrupt(:2631)`、`turn/steer(turn_updates.go:63)`；`skills/config/write(:311)`；`config/mcpServer/reload(agent_mcp.go:126)`。

服务端 → 我方：`turn/started|completed`、`thread/tokenUsage/updated`、`thread/status/changed`、`item/started|completed`、`item/agentMessage/delta`、`item/reasoning/*Delta`、`item/commandExecution/outputDelta`、`item/mcpToolCall/progress`、`serverRequest/resolved`、legacy `codex/event`。

服务端请求：`item/commandExecution/requestApproval`、`item/fileChange/requestApproval`、`item/permissions/requestApproval`、`execCommandApproval`、`applyPatchApproval`、`mcpServer/elicitation/request`、`item/tool/requestUserInput`、`item/tool/call`（发布文件/上传/生图视频）。

### 2.4 一次 Turn 的链路

`ConversationAdapter.Run(:61)` → 准备输入（`prepareInput(:551)`，校验并复制附件）→ `EnsureEngineSession(:534)` 绑定/创建 thread（continuation 语义**在这里实现**：`create_or_resume` 走 thread/resume，缺失则 start）→ `turn/start(:465)` → `waitAppServerTurn`：消费事件、**2 分钟静默后才轮询确认存活**、响应取消 → `turn/completed(:41/:71)` 结束。压缩：上下文溢出且无可见输出时 `thread/compact/start`，随后以空输入重开 turn。记忆：每小时 fork 一个副本线程跑维护，挂 Prompt 尾部最多 +5s。配置：每 turn 比对 Settings 决定 stop/start，`config.toml` 分块重写；profile 变更即清绑定。

### 2.5 授权语义（重要）

**只读模式下 approval 一律 decline，否则一律 accept**（`permission_broker.go`/`activity_decider.go`），真正的边界靠 Codex 自身 sandbox；用户问答走 `MemoryUserInputBroker`（`user_input_broker.go:51`）阻塞等待，超时/取消安全返回。

## 3. DSH 适配器（4.6k 行，24 文件）

### 3.1 启动

`dsh/runtime.go:496 launch` → `:505 exec.Command`，参数由 `:580 dshLaunchArgs` 生成：

```
dsh --profile acp --patch csgclaw-context.patch.yml --patch csgclaw-memory.patch.yml [--patch csgclaw.patch.yml]
```

cwd = workspace，env 屏蔽 `DSH_HOME` 与 API key；`initialize` 要求 `protocolVersion == 1` 且声明支持 HTTP MCP（`:546-560`）。DSH 由 `dshcli` 安装（`@deepseek-ai/dsh@0.1.5-rc.3`，npmmirror，可受管 Node，六阶段安装 `installer.go:16-27`），`provider.go:66` 先 `LookPath("dsh")` 再回落到内置路径。

### 3.2 ACP 方法

`initialize(runtime.go:546)`；`session/new(conversation.go:232)`；`session/resume(:220)`（`compaction.go:53` 复用于压缩后重开）；`session/set_config_option(:266 model / :278 reasoning_effort)`；`session/prompt(:115)`；`session/cancel` 是 **notification**(`conversation.go:119`、`events.go:210/466/510`)；`session/close(:403)`；服务端请求 `session/request_permission`(`events.go:429`)。

通知 `session/update` 的子类型：`turn_end`、`token_usage`、`agent_message_chunk`、`agent_thought_chunk`、`tool_call`/`tool_call_update`、`usage_update`、`context_compaction`（`events.go:33`）。

### 3.3 与 Codex 的关键差异

| 维度 | Codex | DSH |
|---|---|---|
| 协议 | app-server JSON-RPC | ACP JSON-RPC |
| 取消 | `turn/interrupt`，失败仅告警 | 先 `session/cancel` notify，再等终态；**超时强杀进程**(`conversation.go:119-131`) |
| 取消后请求生命周期 | — | `callRetainingOnCancel(acp_client.go:105)` 保留 pending，避免迟到更新被归到新 turn |
| continuation | `EnsureEngineSession` 内 start/resume | `runtime.json` 的 `Sessions[key]` 映射；`require_existing` 无映射 → `ErrorConversationNotResumable`(`conversation.go:203`) |
| 交互 | 授权 + 用户问答 | 仅授权（`request_permission`） |
| 会话恢复 | thread/resume | `session/resume`，否则 `session/new` + configureSession |

### 3.4 风险

1. DSH 取消超时只能 kill，进程内会话状态即丢失。
2. DSH 依赖外部 Node 与 npmmirror 可达性；安装进度最终只存在于内存/UI 提示。
3. `conversation.go:203` 的续接逻辑依赖 `runtime.json`，状态文件被外部改动时行为漂移。

## 4. cliproxy（内部 1.6k 行，嵌入 CLIProxyAPI v8）

给 Codex/Claude Code 提供本机 OpenAI 兼容端点 `http://127.0.0.1:<随机端口>/v1`（`service.go:211`）：

- `ensureStarted(:95)` 惰性启动（gin + CLIProxyAPI），`Shutdown(:366)` 取消 ctx 并等 done；`LocalAPIKey` 固定为 `"local"`，关闭远程管理/控制面板/pprof。
- OAuth 凭据存 `cliproxy-auth` 段，并**自动导入** `~/.codex/auth.json` 与 macOS keychain——便利但把凭据集中到 CSGClaw 的配置里。
- 用途：让本地 Codex 通过"自己"的 LLM 代理走 OpenCSG 的模型配额/统计。

## 5. runtimecatalog / runtimeassets / codexcli

- `runtimecatalog/service.go:75/138/161`：三类 runtime（codex/dsh/外部沙箱）列表 + DSH 安装状态机（`GET /api/v1/agent-runtimes`、`POST .../install`）。
- `runtimeassets/host_cli.go:13`：定位与可执行文件同目录的 `csgclaw-cli`（供 connector 包使用）。
- `codexcli/bundled.go:21`：只接受 `bin/` 下的 codex；`command.go:9/13` 生成命令。

## 6. 结论

1. **适配器边界干净**：Runtime/Handle 抽象 + registry 无 fallback，使"新执行器"只是新增一个包并注册。
2. **两套协议语义差异被显式建模**：continuation、取消、交互各自实现，`callRetainingOnCancel` 是对"取消后 stale 更新"这类竞态的正确修补。
3. **配置投影是最大复杂度来源**：`runtime_config.go`(1160 行) + skills/mcp/extensions 分块重写 config.toml，每 turn 比对 Settings，出错会留半写入状态（虽有 recreate_state 兜底）。
4. **进程管理是第二复杂度**：进程组、平台文件、workspace 镜像、日志跟随（`process_*.go` 6 文件），Windows 上还要处理 job object（`internal/processgroup`）。
