# 13 csgclaw 通道 + relay —— 让"本地 Agent"被远端与本地参与者驱动

> 覆盖 `internal/channel`(接口契约包 311) + `channel/csgclaw`（binding/conv/delivery 2,194/execution 1,151/ingress 495/interaction 309/notification 1,639 + notification/pull 263/render 739/source 490/state 42）+ `internal/relay`(3,577) + `runtimeextension/connectorcli`(114)。约 **12.2k 行**。

## 1. channel 根包：契约而非实现

`internal/channel` **没有 `Channel` 接口**——它是一个"与传输无关的会话契约包"：

- `types.go`：`Binding{ID,Channel,AgentID,ParticipantID,Enabled}`（`StableID()` 在 ID 为空时回退 ParticipantID，保证重绑定身份稳定）；`TurnContext`（ConversationKey/TurnID/RoomManager/TaskAttempt/ThreadRootID）；`Outcome`、`TurnStatus`、`DeliveryKind`(cot_*/card/file/reaction/comment_reply)、`DeliveryIntent`(含 Sequence/Attempts/NextAttemptAt —— 投递是"带重试的可恢复意图"，不是一次性调用)。
- `source_event.go:36 Event{MessageID,RoomID,Text,Attachments,Mentioned,NotificationOnly,ContinuationOf,RoomManager,ThreadContext}`，`:52 DedupID` 是**跨入口去重键**（本地 IM 与远端 relay 共用）。

每个具体通道（feishu / csgclaw）自定义自己的适配器契约——这是"通道=插件"的落点。

## 2. csgclaw 通道：把 IM 消息变成 Agent Turn

```
im.ParticipantBridge 事件
  → source/source.go:14（订阅桥）
  → binding.Manager（每 Binding 一个 Worker：队列 32、已见窗口 256、并发 8）
  → ingress（去重键 MessageID，ingress.go:493）
  → execution（只要求 Conversations(agentID)，execution.go:30）
  → agentengine
  → delivery（turnBufferKey 聚合回写 im.Service，metadata "csgclaw"→agent_activity）
```

- 会话键（`conv/conv.go:39`）：`"csgclaw-im:"+escape(binding)+":room:"+escape(room)`，非 RoomManager 时追加 `:task:` 或 `:thread:`——与飞书"chat+thread"的维度对齐。
- TurnRequest（`execution/execution.go`）：`AdmissionWait`（新消息**不打断**当前 turn，排队）、`ContinuationCreateOrResume`、`InteractionResolve`；`SourceTurnID` 前缀 `turn-csgclaw-`，由 `sha256(binding+MessageID)` 生成（幂等）。
- `reset` 事件立即 `cancelConversation`（ingress.go:108）并让 generation +1（旧会话的迟到事件因 generation 不符被丢弃）。

## 3. 本地通知的两条路径（重要区别）

| 模式 | 入口 | 说明 |
|---|---|---|
| webhook（推送） | `api/notification_participants.go:23` | 外部系统 POST 进来，校验 Bearer token |
| remote_pull（拉取） | `channel/csgclaw/notification/relay.go` + `pull/supervisor.go` | 本机**主动轮询**远端 inbox（FetchInbox/Ack），按 participant 分别调度 |

> 结论：csgclaw 通道的"输入"有推送与拉取两种来源，但都收敛到同一个 `binding.Worker` 队列，所以执行语义一致。

## 4. render：消息形态

`render/render.go:21 TurnRenderer` 累积：文本、结构化输出、资源链接（Markdown 列表）、Activity JSON（msgtype `com.opencsg.csgclaw.agent.activity` / `.tool` / `.action` / `.question`）。**提问正文走 activity 的 `UserInputQuestionMarkdown` 字段，不是服务端卡片**——即"人在环"的问题在 IM 里表现为一条普通消息 + 结构化的可选答案。

## 5. relay：把本机 Agent 发布到社区

协议子协议 `csgrelay.v1`，capabilities `input_files` / `resource_refs`。

- HTTP：`POST /v1/agents`（发布）、`POST /v1/responses`（调用，带 Idempotency-Key + SSE）、`WS /v1/agents/{id}/connect`（executor 常连）。
- Executor（`relay/executor.go`）：`hello → hello.ack → heartbeat → request → request.started → response.delivering|completed|failed|cancelled → result.ack`；状态持久化为 `executorState{Version:1}`（0600），重启后**先按旧 InstanceID 重放未 ACK 的响应**。
- 发布/取消（`manager.go:621 unpublish`）：先记 `StartupPublicationCancelled`/`Removing`，停 executor，再 DELETE 远端；社区模式下还要 `DeleteExternalRegistration` 补偿（两步可能只成一半，靠状态机描述恢复）。
- 凭据：`DefaultDomainDir("relay")/sha256(baseURL)/publications.json` + client-id（均 0600）；社区模式改用 `ResolveRelayProxy` + SiteCredentials。
- API 侧：`router.go:72 /relay` GET/POST/DELETE → `agent_relay.go:63`；`/relay/agents/{id}/responses` → `relay_chat.go:15`（把 relay 调用翻译成本地 Session 流）。

## 6. connectorcli 扩展

`runtimeextension/connectorcli/driver.go:17` Kind=`connector-cli`：把 Payload{Executable,Environment,Instructions,VersionArgs} 投影成 ExtensionProjection，校验 CanonicalAgentID、绝对路径、5s 版本探测，写入 `<home>/runtime-extensions` 的 extensionstate（Stage/Revise）；Observe 比对 `same()` 与 Generation，不符即报 `CLI projection does not match`。**这是"连接器 = 给 Agent 装一个受版本控制的 CLI"的实现**。

## 7. 风险

1. relay 仅 **host codex/dsh** 可发布，sandbox 拒绝——沙箱 Agent 无法对外服务（安全优先，但限制产品形态）。
2. 换实例后未 ACK 记录即拒启动：单点状态不迁移。
3. session tip 不符则禁分支续接（防止旧 tip 上的分叉污染）。
4. 单并发：busy 直接返回 `agent_busy`（没有排队）。
5. 结果帧 >2MiB 转 `output_too_large`（大输出会静默失败，需在 Agent 侧分片）。
6. unpublish 失败会留下远端注册残影（需人工清理）。
