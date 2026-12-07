# 12 internal/channel/feishu —— 飞书通道全链路

> 覆盖 `channel/feishu` 及 12 个子包（transport 3,139 / execution 1,390 / ingress 1,141 / binding 1,045 / delivery 983 / files 602 / presentation 473 / state 459 / participantprovider 219 / context 185 / interaction 89 / larkcli 99），加 `internal/larkcli`(225)、`runtimeextension/larkcli`(647)。约 **12.2k 行**。

## 1. 端到端链路

```
飞书长连接(larkws)
  → transport/ingress_lark.go  Connect(:64)（15s 就绪超时；:52 注册 message_receive/评论/卡片动作）
  → ingress/intake.go          HandleEvent(:173) → acceptFresh(:274 丢过期/乱序/时钟偏移)
                               → Claim(:28) → admit(队列 32) → 8 worker process(:365)
  → execution/runner.go        Submit(:107) → run(:170)：以 AdmissionSupersede 跑 Turn
  → agentengine                 （engine 侧取消旧 turn、按 conversation key 隔离）
  → delivery/dispatcher        drain(:143) → deliver(:382) 发卡/更新文件/表情/评论
  → transport/outbound.go      Reply/Create 二选一（:299），uuid 幂等（:439）
```

管线由 `binding/worker.go:83 pipelineWorker` 组装：transport → state.Store → delivery.Dispatcher → files.Preparer → execution.Runner → interaction.Handler → ingress.Intake；`binding/manager.go:192` 每 30s 按 binding+凭据指纹增删/重启 worker。

## 2. 会话键与幂等（关键设计）

- `context/conversation.go:10 ChatConversationKey` = `sha256(binding + chat + thread)`。
- `:26 TurnID` 由 `message_id` 派生 → **飞书消息天然幂等**：同一条消息重复投递不会重复执行（Engine 的 TurnResult 重放也会命中）。
- 只有 ThreadID 建独立会话，RootID 不算（与 im 的"thread 根消息 id"语义需要对照理解）。
- `@` 规则（`context/mention.go:15`）：p2p 全收；群聊/话题必须**精确 @ 本 bot**；`:34` 只剥离本 bot 的 mention，保留其他人的（供模型理解上下文）。
- 评论（`ingress/comment.go:30`）：必须 @ bot 且字段齐全，16KB 截断；卡片动作必须能由本地投递记录反查，否则判过期（防重放旧卡片）。

## 3. transport（3.1k 行，最厚）

- `http.go:14`：单次尝试 HTTP 客户端（2min 超时、禁重定向）——**一次 API 调用 = 一次网络尝试**，重试策略上移到调用方，便于精确计数与错误分类。
- 发送：`Reply`（回复）与 `Create`（新消息）二选一；卡片 2.0 + `update_multi` 支持原地更新。
- COT 流式（`cot.go:99/122/135`）：本地预算 1024B/事件、16 事件、16KB/请求（`cot_limits.go:13`）——飞书对卡片更新有频率与体积限制，预算是防 429 的第一道闸。
- 错误：`errors.go:17` 脱敏 256 rune；`:73` 可重试码（99991400 / 429 / 5xx）；token 失效重取一次。**没有主动 QPS 限流**。

## 4. 绑定与执行

- `binding/resolver.go:97`：只为 **codex/dsh 非沙箱** Agent 取 participant 凭证；一个飞书 App 有多 owner 时整体剔除（避免身份歧义）。
- `execution/interaction.go:157`：应答者必须 == 发起者，且 Turn 仍是最新（防旧审批卡被点）；审批卡 `presentation/interaction.go:19`（选项按钮/表单/取消）。

## 5. 流式输出与文件

- 600ms 节流；`presentation/run.go:76` 在 26000B 内分片并**续接 code fence**（保证代码块不被截断成两段渲染）；COT 独立 600ms 批量。
- 入站：8 文件 / 20MB（单文件）/ 50MB（合计）；staging 200MB / 32 文件 / 4 并发（`files/authorize.go:11`、`files/quota.go:27`）；下载两次大小校验后 `O_EXCL 0600` 落私有目录。
- 出站：8 文件 / 50MB。

## 6. larkcli 三层

1. `internal/larkcli`：包装官方 `lark-cli` 子进程（auth status、config 裁剪单 App）。
2. `runtimeextension/larkcli`：做成 Runtime 扩展，按 Agent 生成私有投影并注入 `LARK_CHANNEL*`；**仅 4 条免确认命令白名单**。
3. `channel/feishu/larkcli:40`：把 participant + 短期 token 编码成 payload 交给执行侧。

## 7. 风险

1. **队列/去重/投递记录全在内存**：重启后可能重复执行（虽有 message_id 幂等兜底，但卡片动作记录丢失）。
2. 无主动 QPS 限流，仅 3 次退避（`delivery.go:364`），高峰易 429。
3. 未实现撤回：失败卡片残留，用户会看到"僵尸消息"。
4. 重启后旧卡片全部失效（按钮点击被判过期）。
5. COT 预算是本地估算，飞书侧规则变化后仍可能被拒。
6. 群聊**无发送者白名单**，仅靠 @ 约束——任何群成员 @ bot 都能触发执行（需在 Agent 侧用工具权限兜底）。
7. `binding/manager.go` 的 30s 轮询使绑定变更最大 30s 生效延迟。
