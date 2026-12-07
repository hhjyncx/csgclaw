# 03 internal/api —— HTTP 层与 SSE 会话

> 覆盖 `internal/api` 117 个非测试文件、**30,857 行**（最大单包，占全仓 15%）。

## 1. 装配与鉴权

- `Handler` `handler.go:60`；构造 `NewHandlerWithAuth(:764)` 注入 `serverAccessToken`、`serverNoAuth`。
- `Routes()` `router.go:11`：**唯一的全局中间件**是 `h.authorizeAppPlatformRequests`（`:14`）；`registerCoreRoutes(:24)` + `registerChannelRoutes(:373)`。
- `authorizeAppPlatformRequests` `app_platform_auth.go:49`：只拦 `/api/*`。`Bearer agent.*` → `agentForAuthorization(:24)`（验 token + Agent 未归档）→ `authorizeAgentPlatformRoute(:117)` **逐路径白名单**：
  - manager 专属分支；`scheduled-tasks(:232)`；`agent-tasks`/`teams`；`agents/{id}/llm|mcp|connectors`；`rooms/*/attachments|tasks|task-context`；`messages` 读写（并重写 body 的 sender）；channel participants。
  - 越权 → 403 `agent_access_denied`；坏 agent token → 401 且**绕过 NoAuth**。
- 管理面无全局中间件，每个 handler 自查 `validateServerAccessToken(handler.go:996)`（`serverNoAuth` 恒真）或 `validServerCredential(:1007)`（access token 或 desktop session token）。局部中间件：`guardArchivedAgent(agent_archive.go:226)`、`requireWorkspaceAccess(agent_workspace.go:31)`、`authorizeDescriptionRequest(description_access.go:17)`（loopback + 同源 Origin + 强制 JSON）。

> **安全观察**：`config/server`（读写含 token）与 `upgrade` 两个最敏感的 handler 没有走统一鉴权 helper，依赖各自实现；建议审计（见 §6）。

## 2. 文件分组

| 组 | 文件 | 代表 handler |
|---|---|---|
| 总装 | `handler.go`(4384 行,121 handler)、`rest_handlers.go`(115 个一行转发)、`router.go` | `handleAgents:1155`、`handleAgentByID:1192` |
| agents 域 | `agent_*.go` | `handleCreateAgentWorker:1789`、profile/workspace/memory/skills/mcp 子资源 |
| 会话/SSE | `agent_session*.go`、`session_model.go`、`message_page.go` | `createAgentSessionResponse:133`、`runSessionResponse:231` |
| 房间/任务/团队 | `room_*`、`task_*`、`team*.go`、`autonomous_*` | `handleCreateRoomTask(room_tasks.go:219)`、`handleRoomTaskStop(room_task_control.go:111)`、`handleCreateTeam(team.go:41)`、`handleClaimNextTask(team.go:350)` |
| IM/参与者 | `participant*`、`message*`、`attachment*`、`room_unread` | `handleCreateMessage(handler.go:3253)`、`PublishParticipantEvent(participant_bridge.go:40)`、`handleAttachmentByID(attachments.go:139)` |
| 技能/MCP/知识库 | `skills*`、`mcp_*`、`knowledge_bases` | `handleSkillUpload(skills.go:39)`、`handleMCPServers(mcp_servers.go:22)`、`handleMCPFileBridge(mcp_file_bridge.go:32)` |
| relay/hub | `relay_*`、`agent_relay`、`hub_*`、`remote_hub` | `handleRelayChat(relay_chat.go:15)`、`runCloudTask(relay_task.go:99)`、`handleHubTemplates(handler.go:1964)` |
| LLM/provider | `llm.go`、`model_providers.go` | `handleAgentLLMChatCompletionsByID(llm.go:97)` |
| 连接器/飞书/浏览器 | `connectors*`、`connector_*`、`feishu*`、`lark_cli`、`browser`、`scion_login` | `handleAgentConnectors(connectors.go:226)`、`createFeishuRegistration(feishu_registration.go:67)` |
| 系统 | `auth*`、`config_handlers`、`diagnostic*`、`upgrade` | `handleAuthLogin(auth.go:156)`、`handleUpgradeApply(handler.go:1119)` |

## 3. 会话流式（agent_sessions.go）

一次 Responses 风格请求：

```
POST /api/v1/agents/{id}/sessions/{sessionID}/responses
  createAgentSessionResponse:133 (首轮 userInput 授权、反序列化)
   └ runSessionResponse:231
       ├ addSessionTurn:482  → 登记 agentSessionTurn{cancel}，key=agentID+"\x00"+sessionID
       ├ newAgentSessionEventStream:936 (text/event-stream, X-Accel-Buffering: no)
       ├ startHeartbeat:976  → 每 15s (agentSessionHeartbeatInterval:46) 写 ": heartbeat\n\n"
       └ Conversations(agentID).Run(ctx, turn, sink)
             └ writeEvent:960 ("event: <type>\ndata: <json>" + ResponseController.Flush)
       └ writeCompleted:1168 → message_delta(stop_reason=end_turn) + message_stop
```

**重放/去重**：不用 Last-Event-ID，而是 `restorePendingText:1057` 把 `event.RecoveredText` 与已发文本做前缀 diff 只补缺口；工具调用间文本进 `pendingTools` 缓冲，`flushPendingText:1099` 按 tool_use 顺序释放——这保证 tool_use 与文本的严格交错顺序。

**取消**：`cancelAgentSessionResponse:424` → `cancelSessionTurns:494`（ctx cancel + `Conversations().Cancel`）；userInput 轮次需管理凭据，否则 `errSessionAuthorization`。

**通用事件流**：`GET /api/v1/events` → `handleIMEvents`(handler.go:3534)，`: ping` 心跳 `sseHeartbeatInterval`(:166)，**无任何重放缓冲**：断线期间的 IM 事件永久丢失（前端只能重连后全量重取）。

## 4. 资源域要点

- **agents**：GET 会带 `ProbeRuntime`（可观测探测，2s 超时）；创建走 hub 模板 + `defaultWorkerCreateSpec:677`。
- **rooms**：`handleLocalRoomByID:2658` 的 PATCH 需 `allowRoomManagement`；cloud agent 房间配置只读；成员邀请 `handleAddRoomMembers:3494`。
- **tasks/team**：房间任务 plan/start/claim/review/stop/recover + 事件投影；团队任务 `claim-next`/approval/events，`requireTeamComponents(team_support.go:27)` 校验依赖注入完整性（fail-fast）。
- **messages**：`handleCreateMessage:3253`（160 行；multipart、资源引用、桥接 sender 解析）；分页 `writeMessagePage(message_page.go:15)`；未读 `readUnreadMessages(room_unread.go:26)`。
- **skills/mcp**：本地扫描 `listSkills(skills.go:252)`、更新检查 `handleSkillUpdatesApply:240`、远端安装 `handleSkillInstall:131`；MCP CRUD + `probeMCPServer(mcp_servers.go:99)` + `resolveMCPServerSource:78` + marketplace/file-bridge 代理。
- **relay**：`handleRelayChat(relay_chat.go:15)` 代理远端 responses；`awaitCloudTask(relay_task.go:356)` 含重试与恢复判定。
- **auth**：status/login/logout/callback；回调只允许本地回跳（`isLocalReturnURL:317`）防开放重定向。
- **llm 代理**：per-agent `/llm/v1/{chat/completions,responses}`，鉴权 server token 或该 agent 的 token（`requireAgentLLMID:133`），body 上限 `maxLLMRequestBodyBytes = 128<<20`（`llm.go:21`）。

## 5. 错误映射

- 统一体 `{"error":{"code","message"}}`（`writeCodedAPIError(lark_cli.go:145)` + `writeJSON(handler.go:3622)`）。
- `writeAPIError(handler.go:2606)` + `knownAPIError(:2613)`：`room_not_found`→404、`room_has_active_tasks`/`autonomous_member_has_work`→409。
- 会话用 OpenAI 风格 envelope（`agent_sessions.go:1387`）：400/413/415→`invalid_request_error`、401→`authentication_error`，超时 504 `response_timeout`。
- **不一致**：相当多 handler 直接 `http.Error` 纯文本（`config_handlers.go:25`、`feishu.go:63`），客户端必须兼容两种形态。

## 6. 风险清单

1. `handler.go` 4384 行 / 121 handler，是明显的"上帝文件"；`rest_handlers.go` 115 个一行转发层使改签名容易漏改。
2. 管理鉴权分散：`config/server`、`upgrade` 未调用统一 `validateServerAccessToken`。
3. `/events` 无 Last-Event-ID 与重放，IM 事件断线即丢；只有会话端点靠 Engine 的 TurnResult 缓存补。
4. SSE 同步 Write+Flush，慢客户端会阻塞该请求的事件循环（无独立背压队列）。
5. 校验重复：session_id/鉴权/turn model 在 create 与 `runSessionResponse` 各做一遍。
6. `agent_platform` 白名单是"逐路径 if"堆叠，新增路由忘加分支会默认 403（安全但易误伤），需配测试。

## 7. 与其它层的关系

```
HTTP → api.Handler → agentengine(contract) / im.Service / team / roomtask / taskcore / skill / mcp / relay / upgrade / config
                        └→ runtime(codex|dsh) → 子进程
```

api 是**唯一的 HTTP 入口**，也是前端、CLI（通过 http_client）、channel 外部回调的共同边界。
