# 04 internal/im + participant —— 协作内存库、消息、线程、参与者

> 覆盖 `internal/im`（30 文件 9,986 行）、`internal/participant`（2,667 行）+ `participant/feishubind`、`internal/agentsession`（327）、`internal/activity`（691）。类型本体在 `internal/apitypes`（1,717 行），im 只做 alias（`service.go:30-121`）。

## 1. 定位

im 是**"协作团队 + 会话"的内存文档库**：所有实体常驻内存 map，磁盘只是持久化镜像。它的核心不是"聊天"，而是**为多个 Agent + 人类提供共享的、可被事件驱动的工作台账**：房间、成员、消息、线程、未读游标、自治状态、任务会话、工作区。

## 2. 数据模型（apitypes/types.go）

| 类型 | 位置 | 要点 |
|---|---|---|
| `User` | `types.go:34` | 人类与 Agent 统一抽象（Agent 也是 user，role=worker/manager） |
| `Message` | `types.go:72` | Sender/Role/Content/Thread/RelatesTo/Attachments；私有字段 `room_sequence`（房间内单调序号）、`MemoryExcluded`（不进记忆） |
| `MessageAttachment` | `types.go:93` | 元数据 + blob 引用 |
| `ThreadSummary` / `ThreadState` | `:142` / `:158` | 线程根 id、参与人、上下文快照、摘要、状态 |
| `Room` | `:302` | Members/Messages/Threads/SessionID/TaskSession/AutonomousState/ContextUsageEpoch |
| `Participant` | `participant.go:5` | 外部通道参与者（channel/type/agent 绑定/生命周期） |

## 3. 持久化布局（`~/.csgclaw/` 下）

```
state.json                        主索引（users + rooms；房间内 messages 只存相对路径）
sessions/<roomID>.jsonl           消息流（RFC3339Nano，单行 ≤56KiB；超限溢出 blobs/，行内留 blob_ref）
sessions/blobs/                   大内容
threads/<roomID>/<rootID>.json    线程上下文（快照 ≤32KiB）
assets/objects/<id>.json          附件元数据
assets/blobs/sha256/<sha>         附件内容（内容寻址去重）
workspaces/<roomID>               协作工作区（room_workspace.go:52）
```

关键设计：**单行 56KiB 上限 + blob 溢出**避免 JSONL 行长爆炸；**内容寻址**天然去重；线程上下文与消息流分离，使"读时间线"不必解析全部线程。

## 4. 子系统

### 4.1 事件总线（events.go:60）

订阅者 `chan Event` 容量 16；`Publish` 非阻塞，**满即丢弃**。事件覆盖 message/thread/room/participant/user/team 各级（`message.created`、`room.updated`、`upgrade.status_changed` 等）。这是 `/api/v1/events` SSE 与前端实时刷新的数据源。

### 4.2 投递

- `CreateMessageOnce(service.go:2339)`：`client_message_id` 幂等，锁内失败 `rollbackRoom` 快照回滚。
- `DeliverMessageContext(:2456)`：唯一"发事件"的落库路径——校验 agent 状态、@ 提及、relates_to 关系、线程归属，处理可替换（同 ID 同 sender 则更新）与移动（刷新创建时间时重排 `room_sequence`），然后 `saveMessageProjectionLocked → presentMessageLocked → publishMessageCreatedLocked(:2762)`。
- `newMessage(:3894)` 做字段清洗与序列号分配。

### 4.3 线程

`ensureThreadStateLocked` / `rebuildThreadStatesLocked` 从消息的 `relates_to` 重建线程状态；进入线程的上下文快照带根消息前 5 条 + 后 2 条隐藏上下文（见 `docs/tech/im/im-threads.md`）。默认时间线只返回顶层消息，`include_thread_replies=true` 才展开。

### 4.4 未读（仅自治房间）

`AutonomousState.Cursors` 按 (参与者, 线程) 保存 `ReadThrough` + 页 token（5 分钟有效，`autonomous.go:133-451`）——一次"翻页"会话，避免长轮询期间游标漂移。

### 4.5 成员与参与者桥

- `ListMembers/AddRoomMembers/RemoveRoomMembers`：direct 房与 session 房禁止加人。
- `participant_bridge.go:15`：`ParticipantEvent`(:81) 按成员过滤；每个参与者独立 subscribers/pending(≤64)/inflight/seen；**Ack 后才 drain pending**（至少一次投递 + 客户端确认）；向 roomtask 暴露 `RoomContext`、`EndWorkerTurn` 注入点。

### 4.6 自治（autonomous）

`PauseAutonomousRoom` 用水位线（high-water mark）确保"取消期间新到的人类消息"不会被重启自治吞掉；自治轮次的 `assignAutonomousSequence` 保证与人工消息同一序列空间。

### 4.7 清理与恢复

`collectUnreferencedAssets`（孤儿附件）、`cleanupSessionFiles/ThreadFiles`（删房间/线程时）、`bootstrap_integrity.go`：state.json 缺失但数据文件仍在时**报错而非静默重建**（`do not delete state.json`），把误删变成可恢复事件。

## 5. participant 包（2.6k 行）

把"外部通道的人"变成"IM 里的人"：

```
channel 事件 → Service.create(:287)
  → bindingTarget(:208) 选/建 worker（可复用 channel 绑定）
  → ensureChannelIdentity  # csgclaw 通道：im.EnsureAgentUser/UpdateAgentUser, role=worker
  → store.Save → syncParticipantChannelUser  # 回写本地 user id
```

`feishubind/bind.go`：人类 `open_id` 与 bot 绑定；强制 `app_id` 跨 Agent 全局唯一；secret 经 `redaction.go` 脱敏。参与者抽象含 lifecycle（active/paused/left）与 `mentionable` 标志——决定消息能否 @ 到它。

## 6. activity 与 agentsession

- `activity`：把 runtime 事件归一为 `RuntimeEventKind`，判定 `RuntimeEventRequiresReliableDelivery`（哪些事件必须可靠投递），提供 `UserInputResponder` 与 `turn_progress.go` 展示快照——**"哪些事件值得给用户看"的策略层**。
- `agentsession/store.go`：外部 Session ID ↔ Engine Conversation Key 绑定；每 agent 一个 append-only JSONL；`pending map + done chan` 合并并发创建（同 session 只建一次）；`repairTrailingRecord` 修复崩溃截断的尾行。

## 7. 一致性与并发

1. 单 `sync.RWMutex` 保护全部 map（简单、可推理，代价是写路径串行）。
2. `Reload(:430)`：先用 `imDiskStamp`（state + sessions/threads 目录 + 各 .jsonl 的 size/modtime）无锁比对，变化才升级写锁重载——多进程/编辑器改动的检测靠这个。
3. 写路径：**锁外准备附件 → 锁内落盘 → 失败回滚**（`cloneAutonomousState`/`rollbackRoom` 截断恢复）。
4. 幂等：`(SenderID, ClientMessageID)` 唯一 + unread token 的 `LastAck`。
5. 崩溃恢复：pending 批次 + 文件锁（unix `O_NONBLOCK`，windows 0）+ JSONL 尾行修复。
6. 线程/任务协作由 `room_message_policy.go` 决定：on-demand 房普通 @ 不派发任务，必须走 `room_task_*`。

## 8. 风险

1. `Reload` 依赖 size/modtime：同尺寸同毫秒改动可能漏检（极端但存在）。
2. 事件通道满即丢——UI 可能少一条消息，且无补偿游标。
3. state.json 与 JSONL 非事务：崩溃可能留悬空引用（有 integrity 检查兜底，但只报错不自愈）。
4. 持久化失败只回滚内存，磁盘可能"半写"（依赖下次加载修复）。
5. 未读页 token 5 分钟过期，客户端重试易报错。
6. 单锁设计使全库写路径串行，房间多、消息量大时是吞吐瓶颈（可拆分 room 级锁）。
