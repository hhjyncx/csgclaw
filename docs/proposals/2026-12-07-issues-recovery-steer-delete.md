# CSGClaw 三个问题的核实与改造方案

> 版本：2026-12-07 · 基于本仓库当前 main（58fe861）
> 结论先行：三个问题**都真实存在**，但性质不同——①是"恢复机制齐全、缺人工确认 + 暂停意愿没落盘"；②是"底层能力已具备、只对内开放了一半"；③是"删除流程的持久化顺序与原子性缺陷"，属于数据正确性问题，优先级最高。

| # | 问题 | 是否成立 | 根因（一句话） | 优先级 | 预估 |
|---|------|---------|---------------|--------|------|
| 1 | 重启后系统自动恢复并重新派发，用户未确认 | 成立 | 重启恢复不读"暂停/停止"意愿，恢复反馈直接唤醒 manager；无人工确认闸门 | P1 | ≈6 人日 |
| 2 | 执行中无法"补充说明" | 成立 | `turn/steer` 已实现但只挂在未读通知路径；没有 API/UI；IM 通道准入是 `Wait`（只会排队成新 turn） | P2 | ≈7 人日 |
| 3 | 永久删除出现"复活"或"空壳记录" | 成立 | 先删运行时/扩展/资源/内存，最后才落盘；失败不回滚、无删除意图记录、启动不对账（默认路径写入已原子，自定义路径不是） | P0 | ≈4 人日 |

## 实施状态（2026-12-07 更新）

**问题 1、2、3 均已实现并验证（PR #2 / #3 / #4）。**

已完成（问题 1）：

| 层 | 文件 | 内容 |
|---|---|---|
| 数据 | `internal/taskcore/{model.go,holds.go,service.go,store.go}` | `Hold{Reason,ActorID,TaskIDs,At}` 落 `~/.csgclaw/tasks/holds.json`（原子写、跨重启）；`Task.RecoveryReason`/`InterruptedAt` |
| 语义 | `internal/roomtask/{holds.go,recovery.go,service.go,projection.go}` | 人类停止/暂停 → 持久 Hold；重启按 `auto/ask/never` 分流；`ask`(产品默认) 只标 `restart_interrupted` + `task.attention`，不产生 feedback、不唤醒 manager；hold 期间 Plan/Start/Dispatch/claim/ResolveRecovery 全部返回 `ErrRoomHeld` |
| API | `internal/api/{room_task_holds.go,room_task_control.go,room_tasks.go,router.go,participant_work.go}` | `GET|POST /rooms/{id}/tasks/hold`、`POST /rooms/{id}/tasks/resume`、`POST /rooms/{id}/tasks/{task_id}/hold|resume`；409 `room_paused`；agent 调用 hold/resume 直接 403；自动暂停时顺带写 paused hold |
| 配置 | `internal/config/restart_recovery.go` | `CSGCLAW_RESUME_AFTER_RESTART=auto|ask|never`（默认 `ask`），无配置文件字段变更 |
| 前端 | `web/packages/app/src/{api/tasks.ts,components/business/ConversationWorkspace/{useRoomTasks.ts,RoomTaskPanel/*,ConversationPane/ConversationPane.tsx},shared/i18n/messages.ts}` | 房间任务面板顶部"已由人工暂停"横幅 + 「恢复」按钮 + 失败提示；3s 轮询 hold 状态 |

验证：`go build ./...`、`go test ./internal/taskcore ./internal/roomtask`、`go test ./internal/config -run ResumeAfterRestart`、`go test ./internal/api -run 'RoomTask|StopParticipant|ParticipantWork|RecoverRoom'`、`npx tsc --noEmit`、`npx vitest run RoomTaskPanel`（6 个用例）、`npx eslint` 全绿；本机实测 `POST /tasks/hold` → `holds.json` 落盘 → `POST /tasks/resume` → 文件删除，`X-CSGClaw-Caller-Agent` 调用被 403 拒绝。

未覆盖：真实"in_progress 任务跨重启"的端到端演练需要协作房间里有运行中的子任务，本机无可用 codex 登录态，故用 `roomtask` 服务级测试（同一 store 重建 Service 模拟重启）覆盖；问题 2/3 未动代码。

---

> 落地形态：每个修复只动 **1 个包 + 1 个接线点**；本地按"分层重建"部署、失败可单层回滚，见「本地开发与部署」一章。建议把 **PR-0（dev-loop + 影响面清单）** 作为第一个 PR 合入，后续 PR 都按单包形态提交。


---

## 问题 1：重启后"自动恢复并重新派发"

### 1.1 现象链（代码事实）

1. 启动时 `internal/server/http.go:187` 调用 `handler.RecoverRoomTaskState()`。
2. `internal/api/room_task_control.go:21` → `internal/roomtask/recovery.go:49 RecoverState` → `:72 recoverUnfinished`：
   - 对每个 `running(c)`（`internal/roomtask/service.go:324`：`in_progress`，或 `assigned && DispatchedAt != nil`）的子任务改写为
     ```
     blocked + RecoveryRequired=true
     ```
     并 `feedback(...)`（`internal/roomtask/service.go:304`，事件 `TargetID = ManagerID`），摘要为
     `"task interrupted by restart; verify the previous execution and saved artifacts before resuming"`；
   - 对历史数据还会**主动催派**：`queued → assigned`、`blocked+WaitingOnTaskID → pending`，反馈文案是
     `"Review this goal and explicitly dispatch ready work..."` / `"...explicitly dispatch if appropriate"`。
3. 这些反馈事件以房间消息形式投递给 **manager**（`internal/roomtask/projection.go:55` 把 `task.feedback` 投影为 `TargetID=ManagerID` 的消息），manager 被唤醒后自行调用
   `POST /rooms/{roomID}/tasks/{taskID}/recover`（`internal/api/room_task_control.go:93` → `internal/roomtask/recovery.go:116 ResolveRecovery`），再 `Dispatch` 重新派发。整个过程**没有任何人类确认**：`requireRoomManager`（`internal/api/room_tasks.go:405`）只校验 `X-CSGClaw-Caller-Agent` 头——带该头的 agent 调用者必须是 manager，而人类/UI 调用不带该头**直接通过**。
4. 用户说的"全部暂停"落在 `internal/api/participant_work.go:214`：停止执行时调用 `im.PauseAutonomousRoom`（`internal/im/autonomous.go:431`），把房间的 `AutonomousState.Paused=true` 持久化；但 **roomtask 恢复逻辑完全不读这个字段**（它只被 `autonomous.go:290` 用来拦未读通知），所以重启后照常恢复。
5. 补充缺陷：`internal/roomtask/recovery.go:11 RequestStop` 只把父任务置 `stopping`，**跳过 in_progress / RecoveryRequired 的子任务**；而 `Terminal()`（`internal/roomtask/service.go:97`）**不包含 `stopping`**，所以这些残留子任务重启后仍会被 `recoverUnfinished` 判定为 "running" → 转 `blocked + RecoveryRequired` 并 `feedback` 唤醒 manager。用户"停了"并没有真正落成"这些任务不许再自动跑"的语义。

> 结论：不是"恢复"本身的 bug（恢复是必要的、且已做成"manager 显式决策"），而是 **(a) 用户意图没有持久化成硬约束；(b) manager 被自动唤醒且没有任何闸门；(c) 重启无法区分"人停的"与"崩的"**。
> 补充两个细节：① `AutonomousState.Paused` 只拦"未读通知"（`internal/im/autonomous.go:290`），不拦 roomtask 的 `task.feedback` 投递（它走 `roomtask/projection.go` 的独立投递路径），所以"暂停"拦不住 manager 被唤醒；② 若 manager 不在线，恢复会一直卡住——也就是说今天的行为取决于"manager 是否活着"，而不是"用户是否同意"。

### 1.2 目标语义

把"用户暂停/停止"从**易失的动作**变成**持久的状态**，并把重启恢复改成**人机确认**流程：

```
用户停止 ──► Room/Task 的 Hold(persisted) ──► 重启后：任务停在 interrupted 态，只通知人，不唤醒 manager
                                                  └─ 人点"恢复" ──► 清 Hold ──► manager 才被允许 recover/dispatch
```

### 1.3 改造方案

#### A. 数据模型（`internal/taskcore/model.go`）

```go
// Snapshot 级：房间级挂起（用户暂停/停止意图，跨重启）
type Hold struct {
    Reason   string    `json:"reason"`     // "paused" | "stopped"
    ActorID  string    `json:"acted_by"`   // 人类 user id；必须是 human
    TaskIDs  []string  `json:"task_ids,omitempty"` // 空=整个房间
    At       time.Time `json:"at"`
}
type Snapshot struct {
    ...
    Hold *Hold `json:"hold,omitempty"`
}

// Task 级：中断原因，替代"只有 RecoveryRequired 一个布尔"
type Task struct {
    ...
    RecoveryReason string `json:"recovery_reason,omitempty"` // "restart_interrupted" | "worker_lost" | "manual"
    InterruptedAt  *time.Time `json:"interrupted_at,omitempty"`
}
```

- 兼容：所有字段 `omitempty`，旧快照读到 nil 即"无挂起"，行为与今天一致（**默认不收紧**，避免升级即变更）。
- 不新增 `Status` 值：`blocked + RecoveryRequired + RecoveryReason` 已能表达"待人工确认"，避免侵蚀 `taskcore` 状态机语义（`internal/taskcore/model.go:9-26` 的常量表）。

#### B. 停止必须落盘（`internal/roomtask` + `internal/api`）

- `RequestStop`（`internal/roomtask/recovery.go:11`）：先写 `snapshot.Hold{Reason:"stopped", ActorID:human}` 并持久化，再取消执行；**同时**把在途子任务标记 `RecoveryReason="manual"`（而不是留成 running）。
- `SuspendRoom` 新方法：对应"全部暂停"按钮，写 `Hold{Reason:"paused"}`，不取消已完成的项。
- 执行侧（`internal/channel/csgclaw/execution` / worklease）在派发前统一检查：`snapshot.Hold != nil → 拒绝`，返回可读错误 `room paused by user; ask them to resume`，让 manager 模型顺手学会"不再硬派"。

#### C. 重启恢复分成三条路（`RecoverState`）

```go
switch {
case snap.Hold != nil:                       // 人停的
    markInterrupted(children, reasonManual)  // 只标 blocked+RecoveryReason=manual，不 feedback、不唤醒 manager
    emitHumanNotice(...)                     // 一条房间系统消息："上次由 X 暂停，N 个任务未完成"
case cfg.ResumeAfterRestart == "never":      // 配置禁止自动恢复
    同上，但文案说明策略来源
default:                                     // "ask"（默认）
    markInterrupted(children, reasonRestart) // blocked + recovery_reason=restart
    emitHumanNotice(...)                     // 人可见；投递时 NotificationOnly=true，避免 manager 起 turn
}
```

关键改动点：**恢复反馈事件的投递要变成"不触发 agent 执行"的通知**。
本仓库已有现成机制：`NotificationOnly`（`internal/channel/source_event.go:15`）只在未读提示路径使用（`internal/channel/csgclaw/execution/unread_updates.go:23`），投递到房间但不会让 agent 重新开工。把 `feedback()` 里面向"重启恢复"的事件改用该标志，或新增 `EventHumanAttention` 由 delivery 层直接落为 `agent_activity` 消息。

#### D. 人工确认闸门（`internal/api/room_task_control.go` 新增）

```http
POST /api/v1/rooms/{roomID}/tasks/{taskID}/recover      # 保持现状，但新增前置检查
POST /api/v1/rooms/{roomID}/tasks/{taskID}/resume       # 人类确认：清 Hold 中该 task，然后允许 recover
POST /api/v1/rooms/{roomID}/tasks/{taskID}/hold         # 人类暂停：写 Hold
POST /api/v1/rooms/{roomID}/tasks/hold/all              # "全部暂停"
```

- `recover` 前置：`if snap.Hold != nil && !isHuman(actor) → 409 {code:"room_paused", message:"user paused this room; a human must resume first"}`。
- `resume` 只允许**人类**（`requireRoomMember` 且 `kind=human`），成功即 `Hold=nil` 或移出 `TaskIDs`，并在任务事件里记一条 `actor=human` 的审计事件。
- manager 侧无新增权限，只增加"被拒绝时如何回复用户"的提示语（写进 roomtask 的 scene instructions）。

#### E. 配置项（`internal/config`）

```toml
[server]
resume_after_restart = "ask"   # ask（默认，人工确认） | auto（保留今天的自动恢复） | never（永不自动恢复）
```

同步位置（仓库约定：改字段必须五处同改）：`internal/config/defaults.go`、`load`、`save`、`onboard`、`docs/tech/config.md`、`docs/tech/config.zh.md`。

#### F. 前端（`web/packages/app/src`）

- `TasksPage` / 房间任务面板：读到 `recovery_reason=restart` 的任务时显示顶部横幅：
  "检测到 N 个任务因服务重启被中断 · [恢复执行] [保持暂停]"，并展示中断时间与上次执行者。
- `api/tasks.ts` 增加 `resumeTask / holdTask`；数据层按仓库约定走 `hooks/api` + `models`（见 `docs/tech/web/architecture.md`），不直接 `fetch`。

#### G. 迁移

- 旧快照无 `Hold` → nil，`resume_after_restart` 默认 `ask`，但对**已存在的** `RecoveryRequired` 历史条目保持原行为（一次性标记 `recovery_reason=legacy`，避免升级后突然卡住正在跑的房间）。
- 若 `[server] no_auth=true`（`internal/config/defaults.go` 注释已声明"单个信任操作者"，见 `01-agentengine.md` §配置），`resume` 仍要求 `acted_by` 是 human 的记录，用于审计。

### 1.4 验收用例

1. 任务执行中 → `POST .../hold/all` → 杀进程 → 重启：任务为 `blocked`、`recovery_reason=manual`，**manager 未起 turn**，房间出现人可见通知。
2. 同上但点"恢复执行" → manager 被唤醒 → `recover` 成功 → `dispatch` 成功。
3. 未 hold 的异常退出（kill -9）→ 重启：`recovery_reason=restart`，manager 未起 turn；人点恢复后才派发。
4. `resume_after_restart="auto"` 时保持今天的行为（回归测试 `internal/roomtask/recovery_test.go`）。
5. manager 在 hold 期间硬调 `recover` → 409 `room_paused`，且不产生"自动重试"风暴（错误文案需让模型看懂）。

### 1.5 风险与取舍

- **不能只靠提示词**：把"要确认"写进 scene instructions 是软约束，模型会忽略；必须在服务端硬拦。
- 恢复与"未读通知"共用 `NotificationOnly` 通道时要注意：该标志同时也决定 `WithUnreadSignal` 的行为，二者语义不同，建议新增独立字段 `AttentionOnly`，避免污染未读逻辑。
- team 任务也走 `taskcore.Service.ReviveExpiredClaims`（启动时复活过期 claim），如需一致的"人工确认"语义，应复用同一 `Hold` 模型（第二阶段）。

---

## 问题 2：执行中"补充说明"（steer）

### 2.1 现状（代码事实）

1. IM 通道准入是等待：`internal/channel/csgclaw/execution/execution.go:64 const builtInIMAdmissionPolicy = agentengine.AdmissionWait`（`:372` 使用）→ 执行中再发消息只会**排成下一个 turn**，不会进入当前执行。
2. `turn/steer` 底座已存在：`internal/agentengine/contract/turn_updates.go` 定义 `TurnInputUpdates{Ready, Latest}`；`internal/runtime/codex/turn_updates.go:63` 已经会调 `appClient.probe(..., "turn/steer", {threadId, expectedTurnId, input})`（500ms 合批、2s 探测、method-not-found 自动关闭）；`internal/runtime/codex/appserver_manager.go:2490` 从 ctx 取出更新。
3. 但唯一入口是 `internal/channel/csgclaw/execution/unread_updates.go:23 WithUnreadSignal`，条件是 `event.NotificationOnly`（"有未读消息"提示），**与用户输入无关**；会话 API（`internal/api/agent_sessions.go`）没有 steer 路由；前端只有"停止"（`web/packages/app/src/api/im.ts:263 stopParticipantWorkRequest`）。

> 结论：能力"差一层 API + UI"，不是从零实现。
>
> 落地补充（2026-12-07 实测）：Windows 下 app-server 的 stdin 管道不支持写超时，`appServerClient.writeProbe` 里 `SetWriteDeadline` 直接返回 `file type does not support deadline`，导致 `turn/steer` 探针永远失败、插话静默丢弃。已在 `internal/runtime/codex/appserver_client.go` 改为"不支持 deadline 时退回普通写入"，并补 `appserver_client_test.go` 回归用例；修复后同一轮内可观察到第二条 `model upstream request`，rollout 中出现 `[Follow-up from …]`。

### 2.2 语义定义（先定清楚，避免把补充说明做成"插队"）

| 场景 | 期望行为 |
|------|---------|
| 用户追加约束/纠错/补充资料 | **并入当前 turn**，在下一个安全点生效，不重跑已完成步骤 |
| 用户提出一个全新任务 | 仍是新 turn（排队），不进当前 turn |
| 当前 turn 已结束 | steer 请求落下时返回 409，前端改为普通发送 |
| 运行时不支持原生 steer | 降级：**本轮结束后立即以"补充说明"续跑**，不让用户重输 |

### 2.3 方案

#### A. 契约层（`internal/agentengine/contract`）

复用现有 `TurnInputUpdates`，补一个公开能力声明：

```go
type SteerSupport string // "native" | "next_turn" | "none"

type Steering interface {
    SteerSupport() SteerSupport
}

// Engine 侧
func (e *Engine) SteerTurn(ctx context.Context, ident TurnIdentity, text string) (seq uint64, support SteerSupport, err error)
```

`Engine.SteerTurn` 在 `active turn` 上投递（`internal/agentengine/engine.go` 已有 `active map`、`controls map`，`activeTurn` 就是天然邮箱）：

- 校验：turn 存在且未取消；`text` 非空、≤4KB；限流（每 turn ≤10 条）。
- 写入 `activeTurn.updates`（`seq++`，关闭/重建 `Ready` channel），`Latest(after)` 返回 `(seq, text)`——与 `contract.TurnInputUpdates` 的语义完全一致。
- 已结束时返回 `ErrTurnNotActive`（前端据此转普通发送）。

#### B. Codex（native）

- 已有 `turn_updates.go` 逻辑不需要重写，只需要让 `TurnInputUpdates` 来自"邮箱"而不是"未读通知"；`expectedTurnId` 用 adapter 当前 turn 的 id（`internal/runtime/codex/appserver_manager.go:465` 已记录 turn/start 的响应）。
- 探测失败（老 app-server 不支持 `turn/steer`）→ 自动降级为 `next_turn`，并把 `SteerSupport()` 报给 UI。

#### C. DSH（next_turn）

- ACP 协议没有 steer 方法（`session/new|resume|prompt|set_config_option|close`，见 `docs/study/02-runtime.md`），Adapter 声明 `SteerSupport()=="next_turn"`。
- Engine 在 `TurnResult` 返回后，如该 turn 的队列非空：用 `ConversationPolicy=create_or_resume` 续起一个 turn，首条输入为
  `"用户在本轮执行中补充说明：<text>（请据此继续，不要重复已完成步骤）"`，并在事件上与主动 steer 区分（`steer_continuation=true`）。

#### D. API（`internal/api`）

```http
POST /api/v1/agents/{agentID}/sessions/{sessionID}/responses/{responseID}/inputs
Body: {"text": "请改用 CSV 而不是 JSON", "mode": "steer"}
200:  {"seq": 3, "support": "native"}
409:  {"code": "turn_not_active"}
429:  限流
```

- 落 transcript：一条 `role=user`、`metadata={kind:"steer", target_response_id:...}` 的消息，UI 显示为"补充说明"内联气泡（审计 + 上下文完整）。
- 同时写 SSE 事件 `turn.input.accepted`，多端同步。

#### E. 前端（`web/packages/app/src`）

- 会话输入框在流式中提供两个动作：`发送为补充说明`（默认 Enter）/ `排队为新任务`（Shift+Enter 或下拉切换）；`support=="next_turn"` 时文案改为"将在本轮结束后生效"。
- 已投递的补充说明以 chip 形式显示在输入框上方（可撤销：撤销需服务端支持 `DELETE .../inputs/{seq}`，可放二期）。
- 数据层：`api/agentSessions.ts` 加 `steerRequest`，`models` 里维护 `pendingSteer`（不依赖 React）。

### 2.4 与问题 1 的联动

hold/pause 只拦**派发**，不拦已运行的 turn；steer 是"让用户不必停止再重开"的正确替代。两者合起来才是"可控执行"：暂停用于"停掉"，补充说明用于"继续但纠正方向"。

### 2.5 验收用例

1. Codex 运行中投递补充说明 → 下一次 step 的输入里含该文本，且 `turn/steer` 请求的 `expectedTurnId` 正确，结果不被丢弃。
2. 运行结束瞬间投递 → 409，前端自动转普通发送（不丢用户输入）。
3. DSH 运行中投递 → 本轮结束自动续跑，且续跑首条消息带"不要重复已完成步骤"。
4. 旧版 app-server（无 turn/steer）→ 自动 next_turn，UI 文案变化。
5. 并发 2 条补充说明 → 严格按 seq 合并、不丢不重（对 `internal/runtime/codex/turn_updates_test.go` 增加 mailbox 用例）。

---

## 问题 3：永久删除的一致性（P0）

### 3.1 破坏顺序与证据

UI `permanentlyDeleteAgent`（`web/packages/app/src/api/agents.ts:637`）与 CLI `csgclaw agent delete`（`cli/agent/agent.go:57`）都走 `DELETE /api/v1/agents/{id}` → `internal/api/rest_handlers.go:37` → `internal/agentengine/agents/resource_controller.go:681 Delete`：

```go
// resource_controller.go:681 顺序
extensions.DeleteExtensions(...)      // 1. 删扩展投影（runtime home 下的文件）
interactions.Interrupt(...)           // 2. 打断在途 turn
DeleteRecord(...)                     // 3. 删运行时/资源/记忆/内存/落盘
```

`internal/agentengine/agents/controller.go:1840 DeleteRecord`：

```go
removeAgentRuntime(...)                 // 删进程 + runtime home
cleanup(30s)                            // 删资源
memoryCleanup(...)                      // 删记忆
s.mu.Lock()
delete(s.agents, key)                   // ← 先删内存
s.clearRuntimeAvailabilityLocked(...)
s.deleteRuntimeRecordLocked(...)
if err := s.saveLocked(); err != nil {  // ← 再落盘；失败直接 return，不回滚
    s.mu.Unlock(); return err
}
```

`internal/agentengine/agents/store.go:609 saveLocked` 有两条路径：
- 默认根状态（`~/.csgclaw/state.json`，`shouldWriteRootAgentsState()` :671）→ `localstore.WriteSection`，**已经是原子写**（`internal/localstore/root_state.go:136-153`：`os.CreateTemp` + `file.Sync()` + `os.Rename`，并保留其它 section）；
- 自定义路径（`s.state` 非默认、或没有 `agents` section）→ `os.WriteFile(s.state, data, 0600)`，**非原子**（截断即写，无 fsync）。

也就是说：**核心问题不是"写文件不原子"（默认路径已解决），而是"破坏顺序 + 无意图记录 + 失败不回滚 + 启动不对账"**。原子性只是把"断电变半截 JSON"的概率降到很低；在自定义路径下这个风险仍然存在。

由此产生用户描述的两种坏结果：

| 崩溃/失败点 | 结果 |
|---|---|
| 步骤 1/2/3 清理成功，`saveLocked` 失败 | 内存已删、磁盘仍有一条记录，但扩展/资源已没了 → **空壳记录**（重启后出现在列表里，点进去报错） |
| `saveLocked` 失败后进程继续运行 | 同上；且**内存与磁盘永久分叉**（直到下次成功写入被别的操作覆盖，可能把"删除"补上，也可能把旧记录整体写回） |
| 写文件过程中崩溃（断电/kill -9） | 默认根状态路径：原子 rename 保护，旧文件完好；自定义路径：`os.WriteFile` 截断 → **state.json 半截 JSON**，下次启动整体加载失败 |
| 删除后重启 | 磁盘记录仍在 → `NewController` 加载 → 智能体"复活" |

另外：`Delete` 要求先 archive（`ArchivedAt != nil`），`DeleteRecord` 里的 `preserveDeletedWorkspace` 只对 archive 场景做工作区恢复，与上述问题无关。

### 3.2 方案：先写意图（WAL）→ 再破坏 → 最后原子落盘

#### A. 统一原子持久化（独立 PR，立刻做）

仓库里**已有现成实现**：`internal/im/asset_store.go:708 atomicWriteReader`（temp + `Sync` + `Rename`，并做了 `CreateTemp` 同目录、失败清理），`internal/localstore/root_state.go:136-153` 也是同样的 temp+Sync+Rename；`internal/im/persistence.go:14 writeFileIfChanged` 还额外做了"内容相同则跳过"。

要做的是**抽到 `internal/localstore` 并收口**：

```go
// internal/localstore/atomic.go
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error // temp+Sync+Rename（Windows 跳过目录 fsync）
func WriteJSONAtomic(path string, v any) error                        // 编码失败直接返回，不触碰原文件
```

- `agents/store.go:609` 的自定义路径分支改用它（默认根状态路径已通过 `WriteSection` 原子化）；
- 保留 `state.json.bak`（上一次成功版本）：`WriteFileAtomic` 成功后把旧文件 rename 成 `.bak`；加载失败时回退 `.bak` 并把坏文件保留为 `.corrupt-<ts>`；
- `im` 的 `atomicWriteReader` 改为调用同一实现（去重，不改变行为）。

#### B. 删除改成两阶段（tombstone）

`persistedState` 增加：

```go
Deletions []DeletionRecord `json:"deletions,omitempty"`
type DeletionRecord struct {
    AgentID string    `json:"agent_id"`
    At      time.Time `json:"at"`
    Phase   string    `json:"phase"` // "intent" | "cleanup_failed"
}
```

`DeleteRecord` 重排为：

```go
// Controller 新增内存字段：deletions map[string]DeletionRecord（加载时从 persistedState 恢复）

rec := DeletionRecord{AgentID: id, At: time.Now().UTC(), Phase: "intent"}
s.mu.Lock()
s.deletions[id] = rec
err := s.saveLocked()          // ① 先落盘"我要删"
s.mu.Unlock()
if err != nil { return err }   // 失败：什么都没破坏，安全退出

err = s.destroyArtifacts(ctx, existing)   // ② 删运行时/扩展/资源/记忆（全部幂等）
if err != nil {
    s.mu.Lock(); s.deletions[id].Phase = "cleanup_failed"; _ = s.saveLocked(); s.mu.Unlock()
    return fmt.Errorf("cleanup Agent artifacts: %w", err)   // 记录意图仍在，交由启动对账重试
}

s.mu.Lock()
current, key, ok := s.agentByIDLocked(id)
if !ok { s.mu.Unlock(); return fmt.Errorf("agent %q not found", id) }
delete(s.agents, key)
delete(s.deletions, id)
if err := s.saveLocked(); err != nil {
    // 回滚内存，保证"内存视图 == 磁盘视图"，失败时 agent 仍然可见、可重试删除
    s.agents[key] = current
    s.deletions[id] = rec
    s.mu.Unlock()
    return err
}
s.mu.Unlock()
return nil
```

要求：`destroyArtifacts` 对每一步都做 `sandbox.IsNotFound` 容错，保证**幂等**（崩溃可重放）。

#### C. 启动对账（关键补漏）

`NewController` 末尾调用 `s.reconcileDeletions(ctx)`：

```go
for id, rec := range s.deletions {
    agent, ok := s.agents[id]
    if ok {
        _ = s.destroyArtifacts(ctx, agent)   // 重试（幂等，NotFound 视为成功）
    }
    delete(s.agents, id)
    delete(s.deletions, rec.AgentID)
}
_ = s.saveLocked()
```

再加一条"空壳检测"：加载时对每条 agent 检查其扩展投影/runtime home 是否存在，缺失则记录 `agentEngineWarning`（写日志与 `/api/v1/diagnostics`），**不自动删**（避免误删用户资源），交由对账或用户决定。

#### D. API / CLI 语义

- `DELETE /agents/{id}`：清理耗时不定 → 返回 `202 {"deletion_id": "...", "status": "pending"}`；立即从 `GET /agents` 列表隐藏（`Deletions` 过滤）。
- `GET /agents/{id}` 在 deleting 中 → `410 Gone`。
- `DELETE ...?wait=true`（CLI 默认带 `--wait`）→ 同步完成后 204。
- 前端"永久删除"显示"正在清理（后台完成）"，并在 30s 后刷新列表；失败时给出重试按钮（重试即再打一次 DELETE，幂等）。

#### E. 崩溃点矩阵（实现后必须逐格测试）

| 崩溃点 | 期望重启后状态 |
|---|---|
| ①之前 | agent 完整存在 |
| ①之后、②之前 | 启动对账重跑 ②③ → 删除完成 |
| ②中途 | 同上（幂等） |
| ②之后、③之前 | 启动对账完成 ③ |
| ③写文件时断电 | 原子写保证旧文件完好 → 重新对账完成删除 |
| ③之后 | 已删除 |

#### F. 迁移与兼容

- `Deletions` 为新增可选字段，旧 `state.json` 直接可读。
- 旧的坏状态（已发生的复活/空壳）无需特殊迁移：空壳会作为 warning 暴露，用户可再次删除（幂等）。

### 3.3 验收用例

1. 注入 `saveLocked` 失败（在 `Controller` 加可替换的 `persist func() error`）：`DeleteRecord` 返回错误后，内存与磁盘**都仍有该 agent**（不再分叉）。
2. 在 `destroyArtifacts` 中途注入失败：`state.json` 里有 `deletions` 意图；重启后自动完成删除。
3. 模拟断电：用 `kill -9` 杀掉正在 `saveLocked` 的进程；重启后 `state.json` 可解析（`WriteFileAtomic`），无半截 JSON。
4. 删除后重启 100 次不复活（表驱动测试 + 真机脚本）。
5. CLI `agent delete --wait` 返回 204；不带 `--wait` 返回 202 且列表立即消失。
6. 并发：删除与更新同一 agent 并发 → 生命周期互斥（`acquireAgentLifecycle`）保证 409/404 而非写坏状态。

---

## 本地开发与部署：分层重建 + 单包改动（PR-0）

> 目标：**改一处代码 → 只重建一层 → 只动一个包**。出问题时能 5 秒内重部署、10 分钟内回滚，且回滚不涉及数据/配置迁移。

### 三层构建边界（"只更一层"的前提）

| 层 | 产物 | 何时需要重建 | 单独更新代价 |
|---|---|---|---|
| Go 主进程 | `bin/csgclaw.exe`（`web/ui.go:12` 用 `//go:embed all:static-dist` 把前端打进二进制） | 改了 `internal/**`、`cli/**`、`cmd/**` | `go build` 增量 ≈2–5s（首次 ~40s） |
| Web 资源 | `web/static-dist/`（Vite 产出，Go embed 的输入） | 改了 `web/packages/**`，且要验证"正式内嵌产物" | `make build-web` ≈37s；**日常用 Vite dev 则 0 重建** |
| Codex 运行时 | `bin/codex.exe` + 同级 `codex-resources/`、`codex-path/`、`codex-package.json` | 几乎不变（固定 0.167.1） | 一次性 201MB 下载，之后复用 |

关键约束（决定了目录布局，不能在代码里改）：

- `internal/codexcli/bundled.go` 的 `BundleLocator.Locate()` **只查 CSGClaw 可执行文件同目录**下的 `codex.exe`，注释明确"never consults environment overrides or PATH" ⇒ 部署目录里 exe 与 codex 必须并排。
- `internal/config` 的 `DefaultDir()` 用 `os.UserHomeDir()` 定 `~/.csgclaw`，serve 没有 `--config` 参数 ⇒ 状态隔离只能靠 `USERPROFILE`/`HOME`（Windows 下 `%USERPROFILE%`）。
- 本地构建的 exe 能过启动校验：`cli/serve/serve.go:400 validateServeInstallation()` 对 `reason=local_build` 放行。

### 一次性准备

```bash
# 1) 前端依赖 + 首次构建（没有 static-dist 时 embed 直接失败 / 首页 503）
cd web && pnpm install --frozen-lockfile && cd ..
make build-web

# 2) 后端二进制
go build -o bin/csgclaw.exe ./cmd/csgclaw

# 3) Codex 运行时（只下一次；重装仓库时可从旧 bin/ 或运行目录直接拷回）
bash scripts/fetch-codex-cli.sh windows amd64 bin

# 4) 固定运行目录：exe 与 codex 并排，状态仍用 ~/.csgclaw
RUN=/c/Users/yncx2/csgclaw-run
mkdir -p "$RUN/bin"
cp bin/csgclaw.exe bin/codex.exe "$RUN/bin/"
cp -r codex-resources codex-path codex-package.json "$RUN/" 2>/dev/null || true
```

> 为什么要有独立运行目录：①避免把 201MB 运行时塞进源码树；②本机已验证"在 DSH 工作区内运行 exe 写 `~/.csgclaw` 会被沙箱拒绝"，工作区外目录无此问题；③`csgclaw stop` / `serve -d` 的 pid 文件与日志都按可执行文件约定走，目录稳定更省心。

### 三条日常回路（按改动面选）

**A. 只改前端（秒级，0 重建 Go）**

```bash
# 终端 1：后端常驻（用已构建 exe，状态保留）
"$RUN/bin/csgclaw.exe" serve --no-browser
# 终端 2：Vite dev server；web/packages/app/vite.config.ts 已把 /api、/healthz 代理到 127.0.0.1:18080
make web-dev          # 打开 http://127.0.0.1:5173
```

TSX/CSS 改动立即 HMR；只有要验收"正式内嵌版本"时才 `make build-web && go build`。

**B. 只改后端（改完 5 秒内生效）**

```bash
go build -o bin/csgclaw.exe ./cmd/csgclaw
"$RUN/bin/csgclaw.exe" stop || true          # pid 在 ~/.csgclaw
cp bin/csgclaw.exe "$RUN/bin/"
"$RUN/bin/csgclaw.exe" serve -d              # 后台起，日志在默认 log 路径
```

状态（房间/任务/智能体/会话）全部保留 —— 这恰好是验证问题 1（重启恢复）与问题 3（删除一致性）的天然环境。

**C. 前后端都改**：A 验证交互 → B 验证服务端逻辑 → 最后 `make build-web && go build` 做一次发布级联调。

**可选自动化**：`go install github.com/air-verse/air@latest`，`.air.toml` 里 `cmd = "go build -o bin/csgclaw.exe ./cmd/csgclaw"`、`bin = "bin/csgclaw.exe"`。但本方案里 B 只有两行，且"何时重启"可控，减少误杀长任务。

### "只改一部分代码"的四条规则（写进评审 checklist）

1. **一个修复 = 一个包 + 一个接线点**。接线点已收口在：路由 `internal/api/router.go`、组合根 `cli/serve/serve.go`、配置 `internal/config`。改功能只碰目标包，接线点最多 +1 行注册。
2. **加能力用 Option / 可选接口，不改签名**。既有范例：`internal/agentengine/option.go:14` 的 `Option`（`WithUnreadUpdates`）、`internal/agentengine/contract` 里用 type assert 探测可选接口（`RuntimeConversationExtension` 模式）。老调用方零改动。
3. **行为开关走配置且默认保持旧行为**。例外：改 `config` 字段按 `AGENTS.md` 要五处同改（loader/saver/onboard/tests/docs）——能用局部常量或运行时只读选项表达的就不要进 config，避免"改一处动五处"。
4. **能外置的不进 core**。自定义工具/连接器 → `internal/runtimeextension` + connector-cli；新渠道 → `internal/channel/<name>` 独立子包（`channel` 根包只有契约类型，没有 `Channel` 接口，天然低耦合）。

### 三个修复的影响面与重建代价

| 修复 | 只动这些文件 | 需要重建 | 影响面 |
|---|---|---|---|
| PR-1/2（③ 删除一致性） | `internal/agentengine/agents/{controller.go,store.go}`（+ 新增 `deletion.go`）、`internal/localstore/*`（如需统一原子写） | Go 5s | 单包 + 1 个测试文件；API/前端语义不变（仍 2xx，只把"未完成"变成 202） |
| PR-3/4（① 暂停/恢复确认） | `internal/taskcore/model.go`、`internal/roomtask/{recovery.go,service.go}`、`internal/api/room_task_control.go`、`web/.../任务面板 + api/tasks.ts` | Go + 前端（dev 可 HMR） | 3 个后端包 + 1 个前端页；`team` 不受影响（`Hold` 只在 taskcore 加字段） |
| PR-5（② 补充说明） | `internal/agentengine/engine.go`、`contract/turn_updates.go`、`runtime/codex/turn_updates.go`、`api/agent_sessions.go`、`web/.../输入框 + api/agentSessions.ts` | Go + 前端 | 契约加可选方法后，DSH/其它 runtime 编译期零改动（type assert 未实现即降级） |

### 已知坑与回滚

- **改了前端没生效**：前端被 `//go:embed` 进二进制。要么走 Vite dev（5173），要么 `make build-web` 后再 `go build`；只 `go build` 不会带上未构建的源码。
- **沙箱**：由 agent 沙箱执行时，工作区内的 exe 会因 ACL 拒绝写 `~/.csgclaw`（实测 mkdir/open 均 Access is denied）；用 `C:\Users\yncx2\csgclaw-run` 或用户自己的终端。
- **隔离实验**：`$env:USERPROFILE="C:\Users\yncx2\csgclaw-dev-home"; "$RUN/bin/csgclaw.exe" serve --no-browser` 得到一套干净的 `~/.csgclaw`，删目录即回滚（删除类修复必须先在这里演练）。
- **回滚策略**：本方案三个 PR 都不引入 schema/配置迁移 ⇒ 回滚 = `git revert` + `dev-loop` 重部署，`~/.csgclaw` 数据无需处理；唯一例外是 PR-2（若启动写 `Deletions` 意图），回滚前需保留 `state.json.bak`。
- **验证只跑目标包**（`go test ./internal/agentengine/agents -run TestDelete -count=1`），跨包改动才 `go test ./...`；前端只跑 `pnpm --filter ./packages/app run check` 的目标用例。

### PR-0 交付物（与本方案一起落地）

1. `scripts/dev-loop.sh` / `scripts/dev-loop.ps1`：`go build → stop → 拷贝 → serve -d → 健康检查`，失败自动回退上一个二进制（保留 `bin/csgclaw.exe.prev`）。
2. `docs/tech/patchability.md`：把"四条规则"与"影响面"表固化为"改动前先填表"的评审清单。
3. 每个 PR 保持"单包 + 接线点"的 diff 形态，便于 cherry-pick / revert。


## 实施状态（问题 2：执行中补充说明，2026-12-07）

| 能力 | 状态 | 位置 |
| --- | --- | --- |
| 运行中把人类纯文本追问注入当前 turn | 已实现 | `internal/channel/csgclaw/ingress`（`steerActive`/`requeueSteered`） |
| 运行时衔接 | 已实现 | `internal/channel/csgclaw/execution` 把 `SteerBuffer` 转成 `TurnInputUpdates` |
| Codex 原生 `turn/steer` + 送达确认 | 已实现 | `internal/runtime/codex/turn_updates.go`（成功后 `Ack(through)`） |
| DSH 等无中途输入能力的运行时 | 自动降级 | 未确认的追问在该 turn 结束后重新入队，保持串行投递 |
| 附件/任务指令/通知/控制命令/其他参与者消息 | 保持原队列语义 | `steerableEvent` |
| 独立 session API 的 steer 端点 | 未做 | 后续可选 |
| UI 上"已作为补充说明发送"的提示 | 未做 | 后续可选 |

验证：`go test ./internal/agentengine/contract ./internal/channel/csgclaw/... ./internal/runtime/codex -run 'Steer|TurnUpdates'`。

## 实施状态（问题 3：永久删除一致性，2026-12-07）

| 能力 | 状态 | 位置 |
| --- | --- | --- |
| 删除意图先落盘（`agent-deletions.json`） | 已实现 | `internal/agentengine/agents/deletions.go`（`deletionJournal`） |
| 意图写入失败即中止，不做任何破坏性操作 | 已实现 | `resource_controller.go` `Delete`（`BeginDeletion` 先于 extensions 清理） |
| 资源已清、记录落盘失败 → 内存回滚 | 已实现 | `controller.go` `DeleteRecord`（恢复 agents / runtimeRecords / runtimes） |
| 启动时收尾未完成的删除 | 已实现 | `controller.go` `ReconcileDeletions`（构造器内调用） |
| 状态文件原子替换（旧式 agent 状态路径） | 已实现 | `store.go` `saveLocked` → `writeFileAtomic` |
| 记录已在、资源已删 → 按意图完成删除，不再复活 | 已实现 | `ReconcileDeletions` 的 `finishDeletion` |
| API 语义（202/410、删除进度查询） | 未做 | 当前仍返回 400/500 并在错误里说明，重启后自动收尾 |

验证：`go test ./internal/agentengine/agents -run 'Deletion|Reconcile|DeleteRecord'`；重启服务后
`~/.csgclaw/agent-deletions.json` 不存在即代表无挂起删除。

## 实施计划（建议拆 6 个 PR）

| PR | 内容 | 依赖 | 规模 |
|----|------|------|------|
| PR-0（P0） | `scripts/dev-loop.{sh,ps1}` + `docs/tech/patchability.md` + 隔离 USERPROFILE 演练 | 无 | 小 |
| PR-1（P0） | `WriteFileAtomic` + `saveLocked` 原子化 + `.bak` 回退 | 无 | 小 |
| PR-2（P0） | 删除两阶段 + 启动对账 + 内存回滚 + 202/410 语义 + CLI `--wait` | PR-1 | 中 |
| PR-3（P1） | `Hold` 模型 + 停止落盘 + `resume_after_restart` 配置 + recover 前置校验 + 人可见通知 | 无 | 中 |
| PR-4（P1） | 前端任务横幅与"恢复/保持暂停"按钮 + 审计事件 | PR-3 | 中 |
| PR-5（P2） | `Engine.SteerTurn` + Codex native + DSH next_turn + `/inputs` API + 输入框"补充说明" | 无（可与 PR-3/4 并行） | 中大 |

**验证命令**（仓库约定）：

```bash
go test ./internal/taskcore ./internal/roomtask ./internal/agentengine/... ./internal/api ./internal/runtime/codex ./internal/im
make fmt && go vet ./...
cd web && pnpm --filter ./packages/app run check   # eslint + prettier + tsc + vitest
```

**手工演练脚本**（每个 PR 都跑一遍）：

1. 创建房间 + manager + 2 个 worker，发一个长任务；
2. 执行中点"暂停/全部暂停" → `kill -9` csgclaw → 重启 → 断言：无 manager 新 turn（看 `~/.csgclaw/im/diagnostics` 或会话列表无新 response）、有"任务被中断"横幅；
3. 点"恢复执行" → 断言 manager 收到一条可行动消息、`recover` 成功、`dispatch` 成功；
4. 新建 agent 并永久删除 → `kill -9` 于删除中途（用 `CSGCLAW_FAULT_INJECT=delete-after-intent` 之类的测试钩子）→ 重启 → 断言不复活、无空壳；
5. 执行中在输入框发"补充说明" → 断言下一 step 的 prompt 含该文本（Codex 查看 app-server 日志里的 `turn/steer`）。

## 风险与取舍

1. **默认值保守**：`resume_after_restart=ask` 会让"无人值守的长任务"在重启后停住——这是刻意的安全取舍；需要自动化的用户可显式设 `auto`，并在文档里写明。
2. **steer 的语义边界**：并入当前 turn 会让"执行中发消息"不再等价于"新任务"，这是产品语义变化，需要在 UI 上显式二选一，不能静默改变老行为。
3. **两阶段删除的复杂度**：引入 `Deletions` 后，所有"列表/查找"路径都要过滤 tombstone（`agentByIDLocked`、`List`、`archive-impact`），漏一处就会看到"幽灵 agent"；PR-2 里应加一个统一的 `visibleAgents()` 出口。
4. **不改 `taskcore` 状态机**：用 `Hold` + `RecoveryReason` 表达意图，而不是加 `paused` 状态，减少对 `team`/`roomtask` 共用内核的冲击。
5. **审计**：三个改动都应落 `TaskEvent`/agent 日志（`actor=human`），否则"谁在重启后批准了恢复"无法追责。

## 附：涉及文件清单

- 恢复/暂停：`internal/roomtask/recovery.go`、`internal/roomtask/service.go`、`internal/api/room_task_control.go`、`internal/server/http.go`、`internal/im/autonomous.go`、`internal/api/participant_work.go`、`internal/config/*`、`web/packages/app/src/pages/*`（任务面板）
- steer：`internal/agentengine/engine.go`、`internal/agentengine/contract/turn_updates.go`、`internal/runtime/codex/{turn_updates.go,appserver_manager.go}`、`internal/runtime/dsh/*`、`internal/api/agent_sessions.go`、`web/packages/app/src/api/agentSessions.ts`、`web/packages/app/src/models/*`
- 删除：`internal/agentengine/agents/{controller.go,store.go,resource_controller.go}`、`internal/localstore/*`、`internal/api/rest_handlers.go`、`cli/agent/agent.go`、`web/packages/app/src/api/agents.ts`
- 文档同步：`docs/tech/architecture.md`、`docs/tech/config.md`(+zh)、`docs/tech/api.md`、`docs/tech/im/im-threads.md`、`docs/proposals/`（本文件）
