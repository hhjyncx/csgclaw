# 14 Web 前端 —— React 19 + Vite 的分层实践

> 范围：`web/packages/app/src` 1,543 文件 + `web/packages/csgclaw-ui` 83 文件。核心 11k 行 TSX 已精读（数据层、会话、工作台、Agent/设置页、共享包与工具链）。

## 1. 分层纪律（文档 + 实测一致）

```
main.tsx → bootstrap（provider/theme/error boundary）
        → routes（纯映射）→ pages（薄壳）→ components/business（可复用业务）
        → hooks（workspace controller 组合式）
        → api（HTTP 边界）/ models（纯领域逻辑）/ shared（i18n/theme/realtime/storage）
```

**实测结论**：
- `models/*` 64 个文件除 `models/workspace.ts` 外**零 React 依赖、零 fetch**——领域逻辑可单测。
- `pages/*` 多为 5–30 行薄壳（`ConversationPage` 12 行、`TeamPage` 12 行、`AppsPage` 9 行、`ComputerPage` 30 行、`WorkspacePage` 12 行），数据与回调统一经 `controller.*ViewProps` 注入。
- `components/ui/index.ts` 只有一行 `export * from "csgclaw-ui"` → **UI 原语全部来自独立包**。
- 路由真相在 URL：`models/routing.ts:125 paneFromLocation()` / `pathForPane`；`workspaceTab` 只是 store 里的镜像状态（`useWorkspaceShellController.ts:84` 双向同步）。

## 2. 数据层

**请求**（`api/client.ts`）：`request/requestWithResponse` 处理 JSON body、204、空响应；`apiErrorFromText(:179)` 解析 `{error:{code,message,billing_url}}` 为 `ApiError`；`resolveRequestPath(:96)` **去掉前导 `/`**（同源代理 + baseURI）。另有 `requestText` 用于非 JSON。

**缓存**：单 `queryClient`（`bootstrap/queryClient.ts`：staleTime 2s、retry 1、不随 focus 刷新）；key 全部 `["workspace", …]`（`workspaceQueryKeys` 带 search/agentID/path 维度）；bootstrap query 合并旧缓存以保留已加载历史。

**轮询节奏**（实测）：agents 启动期 1.5s/5s、modelProviders 10s、MCP pending 500ms、任务板 3s、登录 1s、runtime 安装轮询、memory 面板 1.5s。

**实时**（`shared/realtime`）：`sseSharedWorker.ts` 同名 Worker 跨标签页共享一条 `EventSource`，指数退避 3→30s；`imEvents.ts` 管建 worker/回退/解析/连接状态。事件消费在 `useWorkspaceRealtime`：**先 `setBootstrapData(d => applyIMEvent(d, payload))` 归约整棵 IMData 写回 query cache，再分发** conversation/floating/turnNotification/participantWork；roster 事件 100ms debounce 后刷 agents/bootstrap 并 invalidate teams/scheduledTasks/archived。

**IM 事件 reducer**：`models/conversations.ts:1092 applyIMEvent`，覆盖 participant.work.updated（用 `context_usage` epoch + `updated_at` 防乱序）、message.created、thread.*、room.*（含 attachment_deleted）、user.*。`eventBus.ts` 是死代码（无引用）。

**没有 useMutation**：全部 async action + 手动 `setQueryData/invalidate`（`useAgentController` 内 16 次 invalidate）。

`hooks/useAgentController.ts` 名不副实：它是 **3,477 行的 Agent/Team CRUD 控制器**（创建/模型/MCP/技能/运行时安装/模板发布/私聊打开）；聊天在 `hooks/workspace/useConversationController.ts`（2,372 行），二者由 `useWorkspaceController.ts` 组合（Agent :279、会话 :360、浮动聊天第二个实例 :433）。

## 3. 会话与回合

- 渲染链：`ConversationView → ConversationPane → ConversationMessageList`；**无虚拟化**（`displayMessages.map` 全量渲染，仅相邻相同内容 memo）。
- 过滤：`useConversationController.ts:637` 剔除线程回复；`showToolCalls` 开关过滤工具消息。
- 分页：`useConversationMessageSync.ts` 按 `fetchTranscriptPage(before, etag)` 翻页（ETag/304），暴露 `hasOlder/loadOlder/outline/locate`；上滚 ≤48px 触发加载。
- 自动滚动（`useMessageListAutoScroll.ts:69`）：双 rAF + ResizeObserver + MutationObserver，向上滚轮即暂停、`preserveAnchor` 双帧回填、`MESSAGE_LIST_NAVIGATE_EVENT` 切跟随。
- 流式正文：`useStreamingText.ts:23` 按 grapheme 渐显（24ms/段，>240 字符直出，reduced-motion 关闭）。
- 思考/工具：`TurnProgress.tsx` 的 `ReasoningGroup(:352)` + `ToolRow/StandaloneToolStep`；活动流水在 `ConversationActivityPanel/`。
- Composer（`ConversationComposer.tsx:110`）：草稿 `usePersistedComposerDraft` + `shared/storage/composerDrafts.ts`（key=`userID+roomID`）；附件上限 10 个 / 单 1GB / 总 2GB；Enter 发送、Shift+Enter 换行、IME composing 防误发、方向键选 mention/slash；`sendLocksRef` 房间级锁 + 每 room `AbortController`；abort → `sendStopped`。
- 回合进度：`models/turnProgress.ts:91` 强校验 `metadata.csgclaw.turn_progress`，`revision` 单调；头部显示状态+耗时（1s tick）+工具步数/失败数；`progressGroups` 合并连续同类。
- 协作回合：`models/collaborationTurns.ts:47` 按 `turn_id/source_message_id` 关联（**明确不按时间戳推断**）。
- **无发送队列**：仅 room task 与 cloud chat 的 `queued` 状态；"在跑"来自 `useParticipantWorkStatus`（IM lease + 服务器时钟）。

## 4. 工作台外壳与页面

- `WorkspaceLayout`：双栏侧栏（宽度持久化、可键盘操作的分隔条）+ `<main><Outlet/></main>`；`WorkspaceOverlays` 集中挂载 settings/profile/技能更新/登录/浮动聊天/建团队/升级/AgentProfile 弹层。
- 四个一级 tab：messages / agents / hub / tasks（`workspaceTabForPane`）；上下文区随 pane 变。
- **AgentOverviewPage**（743 行）：`?tab&filter` 是唯一数据源；三 tab 我的/模板/广场；`history.state.agentOverviewList` 存列表状态；置顶 `usePinnedEntities`；右栏按实体类型分派 Hub/云 Agent/AgentView/Team。
- **AgentPage**（AgentView + AgentDetails 3,042 行）：8 个 tab（profile/channels/instructions/memory/skills/apps/mcp/knowledge），按 `runtime_kind`/`memory_supported` 裁剪；**无工作区/日志 tab**；dirty 判断用 `JSON.stringify(draft)!==JSON.stringify(savedDraft)`。
- **TasksPage** 实为定时任务页（`assignment_type==="room"` 重定向到房间任务）；状态机 `pending/assigned/in_progress/blocked/completed/failed`（i18n 含 queued/pending_review/stopping/cancelled）；`resolveTaskSidebarPhase` 给出 idle/planning/dispatching。
- **TeamPage** 12 行 → `TeamDetailPane`（members/records/guide）；**但 `/teams` 路由实际渲染 AgentOverviewPage**（团队入口在 workspace 列表而非路由）。
- **HubPage**：`HubDetailPane` 3,701 行，template/skill/mcp/knowledge 分类 + 搜索 + 文件树 + 版本历史 + 升级/MCP 探测。
- **StartTaskPage**：单页复合 composer（`?cloud/?team/?agent` 决定 target，`key` 强制重挂载），TargetPicker + 协作模式 onDemand/autonomous + `TaskConfigurationToolbar`（workspace_dir）；云侧需 `CloudPrivacyDialog` 同意。
- **ComputerPage**：只显示实体头 + online + 4 项计数 + 运行时区 + Agent 列表——**没有文件树/编辑器/图片预览**（此前文档假设需修正）。
- **AppsPage**：资源只有 **mcp / cli 两类（无 plugin）**；CLIDialog 走 `/cli/connect|login` 并轮询 operation；无独立升级入口。
- **SettingsPage**：Dialog + 13 个 section，`?section=` 驱动（`mcp` 别名→connectors）；**ModelProviderPage** 4 行渲染 `ModelProviderSettings`（预设卡、baseURL/api_protocol/api_key/modelsText、runCheck、Codex/Claude Code 为 builtin 端点只读）；CLIProxy 登录限 `codex|claude_code`。
- **SessionDemoPage**：独立路由，直接 `POST /agents/{name}/sessions/{id}/responses` SSE，只解析 `content_block_delta.text_delta`，`message_stop` 才落库，取消走 `cancelAgentSessionResponse` + abort；无工具/思考块/附件/分页——**裸 API 演示**。

## 5. UI 原语（csgclaw-ui）

`components/ui/index.ts` 全量转出：Button/LinkButton/IconButton、Dialog（Radix 全套）、DropdownMenu、Popover、Select/Combobox、SegmentedControl、Switch、Slider、Checkbox、Tooltip、StatusBadge/StatusDot、EmptyState、FormControls、PanelHeader、Breadcrumb、GlobalNotice、InlineError、DismissibleAlert、QuestionCard。**没有 Table / Sheet / Tabs**：表格用 div 自绘、tab 用 SegmentedControl 或手写 role=tablist、侧滑面板自建。约定：只从 `@/components/ui` 导入，CSS Modules + CSS 变量。

## 6. 共享 UI 包与工具链（实测）

### 6.1 csgclaw-ui（83 文件 / 5,894 行，21 个组件目录）

- 组件：Button（12 variant / 5 size）、LinkButton、IconButton、Dialog、Select、Combobox（614 行：搜索/分组/footer）、DropdownMenu、Popover、Tooltip(+Provider)、Checkbox、Switch、Slider、SegmentedControl、Breadcrumb、EmptyState、InlineError、DismissibleAlert、GlobalNotice、PanelHeader、FormControls（Field/TextInput/TextArea + fieldContext）、StatusBadge、StatusDot、MediaGeneration、QuestionCard。
- 样式：CSS Modules + `--csgclaw-ui-*` 变量；`src/theme.css` 481 行在 `@layer csgclaw-ui-theme`，默认 light，dark 由 `[data-csgclaw-ui-theme="dark"]` 或 `:root[data-theme="dark"]:not([data-csgclaw-ui-theme])` 触发；`CSGCLAW_UI_LEGACY_CLASSES` 控制旧全局类名（app 构建 true / 库构建 false）。
- 关系：app 的 `components/ui/index.ts` 只 re-export；**240 个文件经 `@/components/ui` 使用**，13 个文件直接 import 库；`main.tsx` 先 `csgclaw-ui/styles.css` 后 `globals.css`。

### 6.2 i18n / theme

- zh + en 两套，`shared/i18n/messages.ts` **7,893 行**（zh L3–3844，en L3845+），扁平常量 ≈3,485 键（`errors`/`roles`/`systemEvents`/`taskStatus`/`chatFileSort` 为嵌套）；`resolveTranslation` 按 `.` 下钻，`{name}` 占位；`localizeError`/`localizeAPIError` 按 `error.code` 映射；`uiLab.ts` 另有 754×2 键。
- `theme.ts:6 parseThemeMode` 默认 **dark**；AppThemeSynchronizer 写 `documentElement.dataset.theme`、colorScheme、mermaid 主题，并调桌面端 `setThemeSource`。
- `index.html:8` 内联脚本直读 localStorage 主题，**注释要求与 `internal/server/desktop_security.go` 的 CSP hash 同步**。
- `tokens.css` 768 行 / 694 处变量引用；`:root` light，`[data-theme="dark"]`（:610 起）覆盖。
- Tailwind v4 仅 `@tailwindcss/vite` + `@import "tailwindcss/theme.css" layer(theme); utilities`：**无 tailwind.config、无 `@theme`/`@apply`、不引 preflight**，utility 实际几乎未用。

### 6.3 shared/lib 与 constants

- lib：`classNames`、`writeTextToClipboard`（execCommand 兜底）、`toggleSelection`、`formatFileSize`（十进制 1000 + 边界修正）、`createUUID`（非安全上下文 getRandomValues）、`openOnboardingGuide` 事件。
- constants：`API_BASE_PATH="api/v1"` + `ApiEndpoints`、`MANAGER_*` ID、`PROVIDER_OPTIONS`、`MESSAGE_LIST_BOTTOM_THRESHOLD=24`、`AGENT_STATUS_REFRESH_INTERVAL_MS=2000`。

### 6.4 Vite / TS / Lint / Test

- vite：base `"./"`、alias `@`→src、conditions `csgclaw-source`、dedupe react；代理 `/api`、`/healthz` → `127.0.0.1:18080`；outDir `../../static-dist`；rolldown **双入口** `app` + `sse-shared-worker`（固定文件名 `sse-shared-worker.js`）；manualChunks 仅 `vendor-app`；`chunkSizeWarningLimit=1500`；`pdfjsAssets()` 输出 cmaps/standard_fonts/wasm；dev 下 checker 把 tsc+eslint 叠加到 overlay。
- tsconfig：ES2022 / Bundler / strict / noUnused*。eslint flat（ts recommended + react-hooks + react-refresh）。prettier printWidth 120。
- vitest 复用 vite 配置：jsdom + globals + `tests/setup.ts` + maxWorkers 4；`@testing-library/react` 被 alias 到 `tests/testing-library-react.tsx`（自动包 TooltipProvider）。`check` = eslint + prettier --check + tsc + vitest。
- `web/static-dist` 当前只有 `.gitkeep`（**未构建**）；`internal/server/ui.go` 无 index.html 时返回 503。
- 测试：**341 个 test 文件**（src 137 / tests 204），顶层 test/it ≥414，覆盖 api/models/hooks/components/pages；csgclaw-ui 包内 0 测试，靠 `app/tests/components/*` + `UiStyles.test.tsx`（用 fs 扫组件目录，断言必须是 `.module.css` + 语义变量）。空白：无 zh/en 键奇偶校验、无快照/视觉测试、无 e2e。

### 6.5 坑（工具链层）

1. Tailwind 无 `@theme`，utility 基本不生效（实际全靠 CSS Modules + tokens）。
2. `tokens.css` 与 csgclaw-ui `theme.css` 两套 token 重复，易漂移。
3. en 缺 `iaNoSessions`，无键一致性守卫。
4. `csgclaw-ui/testing/*` 仅在 `csgclaw-source` 条件下可解析（外部复用时踩坑）。
5. 改 `index.html` 内联脚本的空白即破坏 Go 侧 CSP hash。

## 7. 前端坑清单

1. `useAgentController` 命名误导（实际 Agent CRUD）。
2. 消息列表零虚拟化：长会话全量 DOM。
3. 自动滚动双 rAF + 双 Observer，边界场景易抖动。
4. 房间级发送锁：快速连发会被静默吞掉。
5. `turn_progress` 依赖 revision，乱序事件可能回退显示。
6. `TeamPage` 无路由、`/tasks` 被 Navigate 回 `/`——组件存在但入口失效（重构残留）。
7. `AgentActivityPanel` 只被测试引用，生产未用。
8. dirty 判定用 JSON.stringify 全量比较，字段乱序会误报。
9. `paneFromLocation` 直读 `window.location`，测试/SSR 需显式传参。
10. `api/` 除 client 外都是薄封装，无重试/超时统一策略（超时靠各调用点 abort）。
