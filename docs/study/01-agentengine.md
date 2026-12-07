# 01 internal/agentengine —— 引擎、Agent 管理、契约、生命周期

> 分卷说明：本卷覆盖 `internal/agentengine`（16 文件 2,931 行）、`internal/agentengine/agents`（51 文件 16,677 行）、`contract`（14 文件 1,734 行）、`registry`、`lifecycle`、`interactionstate`、`enginetest`。共约 **21.4k 行**，是整个仓库汇聚度最高的子系统：HTTP API、IM 通道、Team、Participant、Task 最终都通过它执行对话。

## 1. 设计定位

AgentEngine = **执行准入 + 状态归属 + 运行时适配器调用** 三件事，明确**不**承担：智能体配置持久化（那是 `agents.Controller`）、消息存储（`im`）、HTTP 序列化（`api`）、通道协议（`channel`）。

compose 根在 `cli/serve/serve.go:655 startServerWithConfigPath`：`conversationEngine := agentengine.New(svc)`，注释写明"一个 Engine 实例同时承担 Agent 管理、HTTP 会话准入与 channel 直接执行"。构造时 `newParticipantService(engine, imSvc)`、`worklease.Registry(participantSvc, imSvc, ...)` 都拿到同一个 Engine——因此 Engine 是**进程内单例**，所有执行入口共享同一份准入/取消/重放状态。

对外暴露的契约在 `internal/agentengine/contract/interface.go`（另见 `docs/tech/agent-engine-decoupling.md`）：

```go
type Interface interface {
    Agents() AgentInterface
    Conversations(agentID string) ConversationInterface
    RuntimeExtensions(agentID string) RuntimeExtensionInterface
}
```

三个资源选择器对应三块职责：Agent 目录、某个 Agent 的对话、某个 Agent 的运行时扩展。`ConversationInterface{Run, Reset, Resolve, Files, PendingInteractions, GetInteraction}`；真正落到运行时适配器的是 `RuntimeConversation{Run(ctx, TurnRequest, EventSink) TurnResult, Reset, Resolve}` 与 `ConversationProvider.Conversation(runtimeID)`。`enginetest/` 提供契约的假实现（`contract.go`、`interaction_contract.go`、`memory_client.go`），让 `api`/`channel` 的测试不依赖真实 Codex/DSH 进程——这是"引擎解耦"能够被验证的关键设施。

## 2. Engine（agentengine/engine.go，934 行）

### 2.1 结构

```
Engine
├─ memory    atomic.Pointer（记忆客户端快照，可原子替换）
├─ runtime   适配器注册表 + 默认 runtime
├─ agents    *agents.Controller（Agent 生命周期）
├─ files     FileStore（Turn 级输入文件）
├─ extensions RuntimeExtensionManager
├─ interactions interactionstate.Coordinator（单次原子认领）
├─ mu + active map[conversationIdentity]*activeTurn
├─   + controls map[conversationIdentity]*conversationControl
└─   + completed map[turnIdentity]completedTurn + completedOrder（上限 1024）
```

`conversationIdentity` = (agentID, sessionID)。`activeTurn` 持有 `turnID`、`cancel`、`controlDone`、`sequence`；`completedTurn` 保存已受理 Turn 的最终 `TurnResult`，用于**同 TurnID 重放**（支持 SSE 断线重连后的重放语义）。

### 2.2 Run 的主流程

`Run(ctx, agentID, sessionID, req TurnRequest, sink EventSink)`（`engine.go:137`）：

1. `preflightTurn(:390)`：agent/session 校验、runtime 解析、InteractionPolicy/ContinuationPolicy 归一化（`:144`）、`resolveInputFiles(:413)` 把附件落到 Turn 目录、`prepareInteraction` 预登记声明式交互。
2. 若 `turnIdentity` 命中 `completed` → 直接重放 `TurnResult`（`:709 complete`，`:707` 附近有 discuss 注释），不重复执行。
3. 若同 ID 已在 `active` → 等待其完成并返回同样结果（幂等）。
4. 否则 `admit(:533)`：空闲则建 turn（`:559`）；`RejectIfBusy` → `ConversationBusy`（`:566`）；`Wait` → 等 `controlDone` 重试（`:570`）；`Supersede` → 若有 control 先等它结束再占位（`:578`），否则 `beginControl(:642)` 取消旧 turn 并等 `controlDone`（`:587`），成功后 `promoteControl(:658)`，失败返回 busy（`:598`）。
5. `promoteControl` 之后才真正调用 `runtime.Conversation(...).Run`，事件经 `emit(:679)` 写回 `sink`：`emitMu` 串行化 → 在 `mu` 内 `sequence++`、补 `TurnID/Sequence`、`Observe/Register` 交互、`append` 到 replay 日志 → 解锁后发事件。**sequence 严格单调、不跳号**。
6. 结束/中断：`complete(:709)` 记录结果（`:709-732`：仅 `result.Dispatched` 才写入，超 1024 丢最旧并 `files.DeleteTurn(:728)`）、`endControl(:670)`、`interruptAgent(:920)` 对活跃 turn 全部 `cancel`。**观察**：`conversationControl.cancel` 在 `beginControl(:642)` 里从未被赋值，`interruptAgent(:923)` 里的 control 级 cancel 分支实际是死代码（turn 级 cancel 仍然有效）。

### 2.3 策略语义的真相

- `AdmissionPolicy`：实现完整（reject_if_busy / wait / supersede 三条路径都有测试）。
- `ContinuationPolicy`：**只做归一化与合法性校验（`:144`、`:152-154`），随后原样塞进 `TurnRequest` 交给 runtime，Engine 自身不做任何 resume/新建分支**。create_or_resume 与 require_existing 的差别由 Codex/DSH 适配器实现（只在 `dsh/runtime.go` 看到真实分支）。
- `InteractionPolicy`：resolve / user_input_only / text_only / reject / skip_user_input，由 `interactionstate` 与适配器共同执行。

## 3. 契约层（contract/，14 文件 1,734 行）

| 文件 | 内容 |
|---|---|
| `agent.go` | `AgentInterface`：List/Get/Create/Update/Delete/Archive/Restore/Start/Stop… 与 `AgentSpec`、`AgentProfile` 视图 |
| `conversation.go` | `ConversationInterface`、`TurnRequest/TurnResult`、`FileStore`、`ConversationBusy` 错误 |
| `interaction.go` | `InteractionRequest`（工具授权/澄清问题/文本输入）、`InteractionResponse`、policy 常量 |
| `event.go` / `turn_event.go` | `TurnEventTextDelta/ThoughtDelta/ActivityUpdate/InteractionRequest/RecoveredText/TextSnapshot` 等 |
| `runtime_extension.go` | `RuntimeExtensionInterface`、`ExtensionSpec{Name,Kind,SourceRef,FailurePolicy}` |
| `memory.go` | `MemoryClient` 接口（`Recall/Store` 之类），由 `agentmemory` 实现 |
| `structured_user_input.go`、`video_generation.go`、`image_generation.go`、`agent_state.go`、`runtime.go` … | 各自领域契约 |

设计约束：contract **不得** import `agents`/`runtime/codex`/`im`；`agents.Controller` 通过 `agent_controller.go` 适配成 `AgentInterface`（`agentengine/agent_controller.go`），Engine 再用它。这样 `api` 只依赖 contract，`codex` 只依赖 contract。

## 4. agents.Controller（16.7k 行，51 文件）

**定位**：Agent 的"期望状态"中枢——创建、启停、重建、归档/删除，以及模型 profile、runtime 选项、MCP、技能、工作区/记忆/指令的校验与落盘。**不执行对话**，但通过 `RuntimeRecord` 与 `runtime` 适配器、`sandbox` provider 交互。被约 196 个文件 import（`api`、`team`、`participant`、`onboard`、`cli`）。

### 4.1 核心类型

- `Controller` `controller.go:182`：门面，内嵌 `Repository`、`ModelConfiguration`、`WorkspaceService`，持有 sandbox manager、runtime registry、extension manager、`lifecycle.Coordinator`（按 Agent 串行化）与全局 `mu`。
- `Agent` `model.go:26`：ID/Name/Role/Status/DesiredState/AgentProfile/SkillStates/MCPServers；**凭据是私有字段，不参与 JSON 序列化**（对应 `AgentProfileView` 脱敏视图 `profile.go:87`）。
- `Repository` `repository.go:10`：内存 map + `~/.csgclaw/state.json` 持久化；管 agents、runtimeRecords、默认 profile、模板 worker 绑定。
- `AgentProfile` `profile.go:63`：model/provider/apiKey/baseURL/env/reasoning effort 等期望配置。
- `RuntimeRecord` `runtime_record.go:19`：观测到的 runtime 实例（ID/Kind/State/SandboxID/AgentIDs/Options）。
- `CreateAgentSpec` `model.go:252`：模板、技能、runtime 选择、凭据、MCP、initShell。
- `WorkspaceService` `workspace_service.go:54`：只读布局/技能摘要分页/日志/导出——**刻意不含生命周期操作**，杜绝绕过锁。
- `ModelConfiguration` `models.go:7`：解析模型与 provider 凭据，只读 Repository 快照，不启动 runtime。

### 4.2 五条主流程

1. **创建**：解析并合并模板（`template_refresh.go`）→ 校验 name/ID（`validate*`）→ replace 语义先删旧 → `provision`（写目录、技能、记忆骨架）→ 安装系统技能（`workspace_skills_transaction.go`）→ `runtime.New` → 落盘。
2. **启动**：`lifecycle.Coordinator` 加锁 → 校验 runtime/MCP 配置 → provision → `Start` → 写 `Info` → 探测可用性（探针 2s 超时，结果缓存 5s）。
3. **更新**：`field_mask` 归一 → **先落盘** → reconcile runtime/MCP → 按需 restart/reload/recreate。
4. **重建**：保留 instructions 与技能事务 → 建新 runtime → 切换 → 删旧 → 失败回滚。
5. **删除/归档**：停 runtime → 清子资源与记忆 → 删记录；归档保留用户工作区（`archive.go`）。

### 4.3 文件分工（按名字归类）

- `controller*.go` / `manager_*.go`：门面与方法分发、manager(内置) Agent 的配置。
- `model*.go` / `models.go` / `model_selection.go`：Agent 记录、模型选择与降级。
- `profile.go` / `credentials*.go`：profile 与凭据（`runtime_credentials`、`api_key` 明文落 state，仅 0600）。
- `runtime_*.go`：runtime 记录、选项、描述、恢复（`pending_runtime_recovery.go`）。
- `workspace*.go`：工作区布局、服务、技能事务、日志导出；`template_refresh*.go`：模板→Agent 的物化。
- `skill_states.go` / `connector_skills.go` / `mcp_servers.go`：技能状态机、连接器技能、MCP server 配置。
- `image_generation.go` / `image_migration.go` / `video_generation.go`：多模态模型配置与旧数据迁移。
- `session_model.go`：会话级模型覆盖。

### 4.4 风险（来自精读）

1. **凭据明文**：`runtime_credentials`、`api_key` 进 state.json（仅文件权限 0600 保护，备份/日志路径需谨慎）。
2. **期望状态先落盘再调 runtime**：runtime 调用失败会留下 `EnvRestartRequired` 类不一致状态，需要 reconcile 兜底。
3. **两套 state 格式共存**：根分段写入 vs 旧单文件格式，靠路径/段落启发式选择，迁移期易踩。
4. **可维护性**：16.7k 行单包 + Controller 三重内嵌（Repository/ModelConfiguration/WorkspaceService），方法归属靠阅读而非编译器提示。

## 5. registry / lifecycle / interactionstate

- `registry.go`（82 行）：`Registry{mu, runtimes map[string]runtime.Runtime, sealed}`；`Register` 拒绝空适配器/空 kind，`Seal` 后拒绝注册；`Get` 未注册即报错（`Runtime adapter %q is not registered`），**明确不回退**；`Close` 按名字排序关闭并 `errors.Join` 汇总。
- `lifecycle/coordinator.go`（229 行）：每个 Agent 一个 gate；执行期只允许并发读，变更期关闭新准入→可中断在途→带超时排空→独占；支持 `context` 取消。默认 drain 超时 2 分钟（`docs/tech/agent-engine-decoupling.md`）。
- `interactionstate/coordinator.go`：交互单次原子认领（同一 interaction id 只能被 Resolve 一次，返回已认领/不存在错误），transcript callback 先于释放 native 请求，secret answer 在公开快照中脱敏；`PendingInteractions` 每次返回**新构造的不可变快照**。

## 6. 与相邻模块的接口

| 方向 | 接口 | 说明 |
|---|---|---|
| api → engine | contract `Conversations(agentID).Run/Reset/Resolve` | `agent_sessions.go:231 runSessionResponse` 把 Turn 事件转 SSE |
| channel → engine | 同上（`channel/csgclaw/execution`） | channel 直接执行，不经过 HTTP |
| engine → runtime | `runtime.Runtime` / `RuntimeConversation` | Codex(app-server JSON-RPC) / DSH(ACP JSON-RPC) |
| engine → agents | `AgentInterface` | 取配置、启动/停止、runtime 选择 |
| engine → im | 不直接依赖 | 由 api/channel 层回写消息 |
| engine → memory | `MemoryClient`（`agentmemory`） | 原子指针替换，热更新记忆实现 |

## 7. 阅读结论

1. **准入模型比文档更正确**：supersede 路径有"先等控制、再占位、再提升"的完整竞态防护；Busy 语义在 HTTP 层被翻译成 409/重试。
2. **重放缓存是 SSE 可靠性的底座**：1024 条 TurnResult + 严格 sequence，使前端断线重连不丢不重。
3. **两个已知缺陷**：`interruptAgent` 的 control.cancel 死代码（全局中断只对 turn 生效）；`ContinuationPolicy` 未在 Engine 层落地（语义下沉到适配器，文档与代码表述不一致）。
4. **扩展点集中在三处**：runtime registry（新执行器）、RuntimeExtension（技能/MCP 投影）、MemoryClient（记忆后端）。
