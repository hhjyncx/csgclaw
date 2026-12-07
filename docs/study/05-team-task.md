# 05 team / taskcore / roomtask / worklease / scheduledtask / agenttask

> 覆盖约 **12.5k 行**。这一层是 CSGClaw "AI 团队"的业务核心：谁有资格做什么、任务如何流转、谁在忙、何时触发。

## 1. 职责边界（六层分工）

```
scheduledtask   定时触发器（interval/daily/...）—— 只负责"到点触发"
   └→ agenttask   最小派发外壳：CreateAgentTask → CreateRoot + DeliverEvent(task_assigned)
        └→ taskcore   通用任务内核：Task/Snapshot/Event/Approval/Presence，状态机+事件事务
             ├→ roomtask   房间内 manager/worker 协作语义：plan/dispatch/review/report/stop/recover
             └→ team       跨 Agent 团队：TeamTask 树、priority、claim-next、approval、Projector→IM
worklease   独立的"谁在忙"租约层（可停止 turn），向 Bus 广播状态
```

装配：`internal/server/http.go:87` 让 roomtask 与 agenttask 共用同一个 `taskcore.Service`（DefaultTasksDir）；team 用 teams 旁的独立 tasks 库；scheduledtask 只依赖 agenttask（`cli/serve/serve.go:1677-1706`）。

## 2. taskcore（2.2k 行）—— 状态与事件的唯一来源

- 按 root 分目录持久化：`tasks.json` + `events.jsonl` + `sequence.json`（schema v2）。
- `Task(model.go:53)`：统一任务记录（assignment_type、attempt、recovery_required、payload）。
- `Status*(model.go:26-39)`：**跨包状态 enum 的唯一来源**——team/roomtask/agenttask 都从这里取，避免各自定义。
- 核心不变量：**状态变更与待发事件在同一提交里落盘**（事件队列随快照提交），因此崩溃后可按 events.jsonl 重放到一致状态。
- 不含业务语义：不关心"团队/房间"，只保证任务记录 + 审批 + presence 的事务性。

## 3. team（6.1k 行）—— 团队任务编排

### 3.1 类型

`team.Service(service.go:66)`（内存状态 + 锁）、`TeamTask(model.go:78)`（parent_id/room_id/depends_on/priority）、`Projector(projector.go:16)`（事件→IM 消息投影 + 幂等键）。

### 3.2 状态机

```
pending → assigned → in_progress → completed / failed / blocked / cancelled
```

主链路：

1. `CreateTask(:486)` → 事件 `task.created`；`AssignTask(:942)` 负责人绑定。
2. `StartTask(:824)`：父任务必须有子任务且依赖完成；绑定 execution_room 后 `dispatchReadyChildrenLocked(:1843)` 把就绪子任务转 `assigned` 并发 `task.dispatched`。
3. `ClaimNext(:1017)`：跨 team 按 **priority → created_at** 选优，一个 worker 全局唯一 claim（claim 成功即转 `in_progress` 且 presence busy）。
4. `CompleteTask(:1172)`：必须 `in_progress`；**父任务不可直接完成**；`result` 必填；随后逐级 `maybeCompleteParentIfAllChildrenDone`。
5. 审批：`RequestApproval(:1340)` / `ResolveApproval(:1414)`（approved→in_progress；rejected→保持 blocked）。
6. 旁路：`blockTask(:1689)`、`FailTask(:1220)`、`CancelTask(:1298)`、`recoverStaleTasks`（心跳过期 → blocked）。

### 3.3 投影

`Projector` 把任务事件转成 IM 消息发到 execution_room，幂等键防重复；发送失败只记 `projection.failed`（不回滚任务状态）。

## 4. roomtask（1.7k 行）—— 房间内协作语义

`Service(service.go:41)` + `Roster(service.go:26)`（manager/worker 白名单）。命令语义：

| 命令 | 语义 |
|---|---|
| **plan** | 只允许 manager 规划父任务，产出 `id_ref` 计划（不派工） |
| **start** | 只激活已规划父任务，**不派工** |
| **dispatch** | manager 显式派工；未依赖就绪则等待前驱被验收 |
| **review** | 验收 `pending_review`：接受 → completed，驳回 → blocked |
| **report** | 收口父任务，要求子任务全部完成 |
| **stop** | 置 `stopping`，取消未认领子任务 |
| **recover** | 把 running 子任务标 `blocked + RecoveryRequired`，防止重放 |

这些语义与 `roomtask/turn_instructions.go` 的 on-demand-manager / worker 提示词模板**一一对应**：模板里硬性规定"先 plan → start → dispatch → review → report"，并声明**任务正文只当数据**（防提示注入）。

## 5. worklease（1.2k 行）—— 谁在忙

- TTL 默认 **15s**，限制在 5–60s；`StartOrRenew` 同 key 必须 `sameMetadata`（否则 `ErrConflict`），revision 递增。
- `UpdateStatus` 限流 10 次/秒。
- `Sweep` 每秒删除过期租约并发 `Idle(Expired)` 事件，写 **70s tombstone** 阻止旧 lease 被复用。
- `RequestStop/Finish` → `released/stopped/stop_timed_out`。
- 广播：`Bus` 发 `participant.work.updated`；`ControlBus` 定向发 `stop_requested`，由 `TurnControlDispatcher` 调 turn controller（csgclaw 侧适配在 `channel/csgclaw/execution/work.go:78`）。

## 6. scheduledtask（0.9k 行）—— 定时触发

- **没有 cron 表达式**：只有 `interval/daily/weekly/biweekly/monthly/yearly/once`；`validateSchedule(schedule.go:22)` 校验 clock/weekdays/month_days 与 `next_run_at` 一致。
- `nextStructuredRun(:107)`：取模保留 interval 节奏；DST 重叠取更早瞬间。
- `Service.Start`：每分钟 ticker → `TriggerDue(:287)`；判 inFlight/active/过期后**先写 Run(triggered)** 再 `agentTask.CreateAgentTask`，成功推进 `NextRunAt`，失败记 failed（at-least-once + 状态可查）。

## 7. 风险

1. 持锁同步发 IM：慢通道会阻塞所有团队状态变更（应改为投递队列）。
2. 投影失败只记事件、不回滚，IM 与任务状态可短暂不一致。
3. team 每次变更全量重写快照 → 写放大。
4. 调度最小粒度 1 分钟，无法秒级。
5. 心跳过期直接转 blocked，需要人工重派（无自动重试）。
6. `Projector` 的批量投影函数是死代码（实际逐条调用）。
7. roomtask 权限依赖 Roster 快照，成员变动与任务执行之间有时序窗口。
