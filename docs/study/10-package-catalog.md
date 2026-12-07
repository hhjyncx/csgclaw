# 10 包目录 —— 152 个包逐一说明

> 统计口径：非测试 `.go`（874 文件 / 203,635 行 / 152 包）。按 LOC 降序。同名父包注意区分（如 `internal/runtime` 与 `internal/runtime/codex`）。

| 包 | LOC | 文件 | 职责 |
| --- | ---: | ---: | --- |
| `internal/api` | 30857 | 117 | HTTP handler 层 + 完整路由表 + 平台鉴权/SSE/会话流（117 文件） |
| `internal/agentengine/agents` | 16677 | 51 | Agent 控制器：CRUD、运行时装配、绑定、会话、任务、模板发布（51 文件） |
| `internal/runtime/codex` | 15812 | 55 | Codex app-server 适配器：JSON-RPC、事件映射、审批、压缩、记忆、配置投影 |
| `internal/im` | 9986 | 30 | 进程内 IM 服务：用户/房间/会话/消息/线程/主持/自治状态与 JSONL 持久化 |
| `internal/apps` | 6719 | 25 | 每 Agent 的 App 资源安装记录与 MCP 连接管理（plugin/mcp/cli） |
| `internal/team` | 6082 | 16 | 团队聚合：成员、任务领取、审批、事件（ClaimNext 优先级排序） |
| `internal/template` | 4713 | 17 | Agent 模板存储：整树版本、agentfile/v1 校验、内置 embed 模板 |
| `internal/runtime/dsh` | 4608 | 24 | DSH ACP 适配器：session/new|resume|prompt|set_config_option|close |
| `internal/llm` | 4107 | 15 | LLM 客户端与协议透传（借用 CLIProxyAPI v8 转发 OpenAI/Anthropic 协议） |
| `internal/diagnostics` | 3725 | 19 | 有界脱敏的回合时间线、请求日志、诊断包与文件捕获 |
| `internal/relay` | 3577 | 15 | CSGRelay 公共 HTTP + csgrelay.v1 executor WebSocket 协议与发布状态机 |
| `internal/modelprovider` | 3284 | 14 | 模型供应商配置：目录、预设、连接检查、能力探测 |
| `internal/channel/feishu/transport` | 3139 | 13 | 飞书 lark SDK 传输层：长连接、发送、卡片/COT 流式、错误分类 |
| `internal/agentengine` | 2931 | 16 | Agent Engine 本体：admission/turn/交互/重放/事件序列 |
| `internal/upgrade` | 2740 | 15 | 版本/渠道推导、升级包下载校验、热切换与 daemon 重启 |
| `internal/participant` | 2667 | 6 | 参与者聚合（user/agent 两类）与飞书绑定辅助 |
| `internal/agentengine/enginetest` | 2665 | 3 | 契约兼容的 Engine 测试客户端（内存实现） |
| `internal/config` | 2404 | 8 | 配置默认值、加载顺序、保存、路径（含 ${ENV} 展开与占位符保留） |
| `internal/channel/feishu` | 2404 | 5 | 飞书通道装配：binding manager + pipeline worker |
| `cli/serve` | 2337 | 8 | serve/stop/desktop-serve 三条启动流与全部依赖注入接线 |
| `internal/mcp` | 2329 | 9 | MCP 服务器配置的存储、探测、file-bridge 与 marketplace 代理 |
| `internal/taskcore` | 2208 | 6 | 任务聚合状态机（team 与 room 共用） |
| `internal/channel/csgclaw/delivery` | 2194 | 8 | 把回合输出聚合回写 im.Service（agent_activity 元数据） |
| `internal/roomtask` | 1742 | 8 | 房间任务编排：plan/start/dispatch/review/report |
| `internal/agentengine/contract` | 1734 | 14 | 资源式契约接口（Interface/ConversationInterface/…） |
| `internal/apitypes` | 1717 | 11 | API 共享 DTO（进程内 IM 类型也定义在这里） |
| `internal/channel/csgclaw/notification` | 1639 | 10 | 本地参与者通知：webhook 推送 + remote_pull 拉取 |
| `internal/cliproxy` | 1582 | 3 | CLIProxyAPI 集成：端口/健康检查/本地 key/认证导入 |
| `internal/agentmemory` | 1513 | 6 | 每用户记忆存储（state.json + MEMORY.md，64KB/8KB 预算） |
| `internal/auth` | 1487 | 3 | 本地认证：登录、会话、JWT（不验签，见 09 卷风险） |
| `internal/migrations/retiredclaws` | 1445 | 9 | 旧版 Claw 数据迁移（OpenClaw/PicoClaw → Codex） |
| `internal/channel/feishu/execution` | 1390 | 6 | 飞书入站 Turn 提交（Supersede）与交互应答 |
| `internal/connectorcli` | 1371 | 7 | 连接器 CLI 子进程驱动（connect/login 操作轮询） |
| `internal/connectors` | 1304 | 3 | GitHub/GitLab/Scion 连接器 OAuth 与 API |
| `internal/apiclient` | 1292 | 4 | CLI 使用的类型化 HTTP 客户端 |
| `internal/browser` | 1273 | 7 | rod Chromium 会话（Agent 与聊天 UI 共用） |
| `internal/worklease` | 1209 | 5 | IM 参与者工作租约（TTL 15s / 5–60 夹紧 / 70s tombstone） |
| `internal/skill` | 1207 | 10 | 技能管理器与目录布局 |
| `internal/channel/csgclaw/execution` | 1151 | 4 | csgclaw 通道的 Turn 执行（AdmissionWait，不打断） |
| `internal/channel/feishu/ingress` | 1141 | 7 | 飞书事件入口：去重、@ 判定、队列与 8 worker |
| `internal/skill/local` | 1133 | 6 | 本地技能目录（安装/卸载/布局） |
| `internal/server` | 1093 | 5 | HTTP 服务器装配：40 个依赖注入、静态 UI、优雅关闭、桌面安全 |
| `cli/completion` | 1088 | 1 | bash/zsh/fish 补全生成 |
| `internal/dshcli` | 1047 | 3 | dsh CLI 子进程包装（ACP profile 与 patch 注入） |
| `internal/channel/feishu/binding` | 1045 | 4 | 飞书 App 绑定与 worker 生命周期（30s 指纹轮询） |
| `internal/channel/feishu/delivery` | 983 | 8 | 飞书投递：卡片/文件/表情/评论 + 有界重试 |
| `internal/skill/installstate` | 961 | 9 | 已安装技能状态（版本、来源、文件指纹） |
| `internal/scheduledtask` | 924 | 4 | 定时任务：结构化 interval（无 cron）与运行记录 |
| `internal/sandbox/csghub` | 900 | 2 | csghub 云端沙箱提供者（Run 恒返回 ExitCode 0） |
| `cli/command` | 878 | 3 | CLI 命令框架：FlagSet/输出渲染/删除确认 |
| `internal/runtime` | 875 | 13 | Runtime 适配器共享接口与目录（conversationconfig/instructions/workspace/extensionstate 的父包） |
| `internal/skill/remote` | 869 | 3 | 远端技能源（ClawHub）读取 |
| `internal/sandbox/boxlitecli` | 815 | 8 | 已退役 boxlite CLI 适配（仅保留 CheckHomeStopped） |
| `internal/sandbox/csghub/csghubsdk` | 812 | 4 | csghub 云端 SDK 客户端 |
| `cli/participant` | 800 | 3 | participant 命令组（别名 pt） |
| `internal/knowledgebase` | 781 | 3 | AgenticHub LLM-Wiki 知识库客户端 |
| `internal/localstore` | 748 | 5 | 本地状态存储（仅进程内锁） |
| `internal/channel/csgclaw/render` | 739 | 1 | 回合渲染：文本/结构化输出/资源链接/activity JSON |
| `internal/activity` | 691 | 4 | 活动记录（参与者在线状态等） |
| `cli/agent` | 685 | 2 | agent 命令组 |
| `internal/runtimeextension/larkcli` | 647 | 6 | lark-cli 运行时扩展投影与白名单 |
| `internal/sandbox/dockercli` | 627 | 7 | Docker CLI 沙箱提供者（默认实现） |
| `cmd/csgclaw-desktop-update-helper` | 616 | 3 | 桌面更新协调器（ready 文件/父进程等待/重启） |
| `internal/channel/feishu/files` | 602 | 3 | 飞书文件传输：配额、两次大小校验、0600 落盘 |
| `internal/utils/filebrowse` | 600 | 5 | 目录浏览 API 辅助 |
| `internal/feedback` | 596 | 4 | 反馈提交 |
| `cli/team` | 548 | 1 | team 命令组 |
| `cli/skill` | 535 | 8 | skill 命令组（ClawHub） |
| `internal/onboard` | 513 | 2 | 首次引导流程（配置/凭据/Agent 创建） |
| `internal/agentengine/interactionstate` | 500 | 1 | 交互单次原子认领协调器 |
| `internal/channel/csgclaw/ingress` | 495 | 1 | csgclaw 通道入口：去重窗口、reset 取消、generation 递增 |
| `internal/mcpschema` | 492 | 3 | 运行时无关的 MCP server 配置 schema |
| `internal/channel/csgclaw/source` | 490 | 1 | 订阅 im.ParticipantBridge 并转交 binding worker |
| `internal/channel/feishu/presentation` | 473 | 3 | 飞书卡片与过程事件映射 |
| `internal/channel/feishu/state` | 459 | 2 | 单 worker 的进程内投递状态 |
| `internal/skill/discovery` | 457 | 3 | 外部技能按引用注册（不复制） |
| `cli` | 454 | 2 | CLI App 框架：注册/全局 flag/输出模式 |
| `cli/task` | 434 | 2 | task 命令组 |
| `internal/modelcap` | 418 | 6 | 模型能力矩阵推导（context window / reasoning efforts） |
| `internal/conversationresource` | 410 | 2 | 会话级文件资源（上传/索引） |
| `internal/skill/catalog` | 396 | 3 | 技能发现协调（不让公共源直接写目录） |
| `internal/runtimecatalog` | 394 | 1 | 运行时安装目录（codex/dsh 可安装性） |
| `internal/runtime/extensionstate` | 365 | 1 | 运行时投影的命名单代（generation）管理 |
| `internal/agenttask` | 361 | 1 | Agent 自身的任务清单 |
| `internal/participant/feishubind` | 336 | 1 | 飞书参与者绑定的共享辅助 |
| `internal/skill/system` | 327 | 2 | 系统内置技能的落盘 |
| `internal/agentsession` | 327 | 1 | 外部 Session ID → Engine Conversation Key 的索引 |
| `internal/channel` | 311 | 2 | 传输无关的会话契约类型（Binding/TurnContext/DeliveryIntent） |
| `internal/channel/csgclaw/interaction` | 309 | 1 | 把 UI 身份映射到 Engine 交互 |
| `cli/csgclawcli` | 305 | 1 | csgclaw-cli 精简远程命令集 |
| `cli/room` | 299 | 2 | room 命令组 |
| `internal/channel/csgclaw/files` | 295 | 2 | csgclaw 通道文件桥 |
| `internal/sandbox/sandboxtest` | 294 | 1 | 沙箱假实现（测试用） |
| `cli/upgrade` | 293 | 1 | upgrade 命令组 |
| `internal/skill/updates` | 279 | 1 | 技能更新检查与人工确认替换 |
| `internal/runtime/conversationconfig` | 279 | 3 | 每会话运行时配置投影 |
| `cli/cloud` | 277 | 2 | cloud（云 Agent）命令组 |
| `internal/runtime/instructions` | 274 | 4 | 指令文件（AGENTS.md 等）组装 |
| `internal/skill/builtin` | 273 | 3 | 内置技能释放到本地目录 |
| `internal/sandboxproviders` | 268 | 5 | 沙箱提供者注册表 |
| `internal/opencsgmcp` | 263 | 1 | OpenCSG MCP Gateway 连接物化 |
| `internal/channel/csgclaw/notification/pull` | 263 | 1 | remote_pull 轮询 supervisor |
| `cli/model` | 255 | 1 | model 命令组（供应商/预设） |
| `internal/processgroup` | 253 | 2 | 进程树管理（Unix setpgid / Windows JobObject） |
| `cli/template` | 249 | 1 | template 命令组 |
| `cli/apps` | 239 | 1 | apps 命令组 |
| `internal/runtime/workspace` | 237 | 2 | 工作区目录解析与校验 |
| `internal/agentengine/lifecycle` | 229 | 1 | Agent 执行/变更互斥协调器 |
| `internal/slashcommand` | 226 | 1 | 斜杠命令注册表（/compact 等） |
| `internal/larkcli` | 225 | 2 | lark-cli 子进程包装（auth status/config 裁剪） |
| `internal/channel/feishu/participantprovider` | 219 | 1 | 飞书参与者 provider |
| `cli/relay` | 208 | 1 | relay 命令组（发布/调用） |
| `internal/channel/csgclaw/conv` | 206 | 1 | csgclaw 会话键构造（binding+room+task/thread） |
| `internal/agentmanager` | 198 | 2 | Agent 管理的兼容层别名 |
| `internal/modelusage` | 186 | 2 | 供应商上报用量归一化 |
| `internal/channel/feishu/context` | 185 | 3 | 飞书会话键、@ 解析、线程规则 |
| `internal/modelpreset` | 159 | 2 | 公共模型服务目录与传输默认值 |
| `cli/message` | 150 | 1 | message 命令组 |
| `internal/sandbox` | 145 | 1 | 运行时无关的沙箱接口 |
| `cli/user` | 143 | 1 | user 命令组 |
| `internal/channel/csgclaw/binding` | 139 | 1 | csgclaw 通道 Binding worker |
| `internal/codexcli` | 135 | 2 | codex CLI 子进程包装 |
| `cli/scheduledtask` | 134 | 1 | scheduledtask 命令组 |
| `internal/app/runtimewiring` | 127 | 2 | Codex/DSH Runtime 的注入选项 |
| `web` | 125 | 1 | Web 资源 go:embed |
| `internal/channel/csgclaw` | 123 | 2 | csgclaw 通道装配 |
| `internal/template/embed` | 121 | 2 | 内置模板 embed 资源 |
| `internal/app` | 118 | 3 | 实例锁（runtime.lock）与启动 bootstrap |
| `internal/runtimeextension/connectorcli` | 114 | 1 | connector-cli 运行时扩展投影 |
| `internal/resourcequery` | 112 | 1 | 与 HTTP/存储无关的确定性资源选择 |
| `internal/codexmodel` | 106 | 1 | Codex 模型列表读取 |
| `internal/channel/feishu/larkcli` | 99 | 1 | larkcli payload（participant + 短期 token） |
| `cli/member` | 99 | 1 | member 命令组 |
| `internal/skill/skillpath` | 92 | 1 | 技能根相对路径标识 |
| `internal/channel/feishu/interaction` | 89 | 1 | 飞书卡片交互 → Engine 交互 |
| `internal/identity` | 84 | 2 | 身份 ID 生成与规范化 |
| `internal/agentengine/registry` | 82 | 1 | 可用 Runtime 实现注册表 |
| `internal/skill/state` | 79 | 2 | 技能状态文件 |
| `internal/desktop` | 77 | 1 | 桌面端桥接（setThemeSource 等） |
| `internal/app/channelwiring` | 74 | 1 | 通知参与者拉取接线 |
| `internal/migrations` | 54 | 1 | 迁移框架（版本化、不可逆） |
| `internal/taskmeta` | 52 | 1 | 任务元数据 |
| `internal/utils` | 50 | 1 | 零散工具 |
| `cmd/csgclaw` | 47 | 1 | 主 CLI 入口（信号 → ctx） |
| `internal/channel/csgclaw/state` | 42 | 1 | csgclaw 通道进程内状态 |
| `cli/connectorpackage` | 35 | 1 | 内置连接器包准备（镜像预装） |
| `cmd/csgclaw-cli` | 34 | 1 | 精简远程 CLI 入口 |
| `internal/runtimeassets` | 30 | 1 | 运行时资源路径解析 |
| `internal/version` | 18 | 1 | Version/Commit/BuildTime（ldflags 注入） |
| `internal/taskconfig` | 18 | 1 | 任务配置字段 |
| `internal/agentworkspace` | 18 | 1 | Agent 工作区路径 |
| `internal/assets` | 13 | 1 | 资源路径常量 |

## 说明

- LOC/文件数来自 `.study/inventory.tsv`；职责来自 01–14 分卷精读与包注释。
- 标"命令组"的 cli 子包只做参数解析与输出编排，业务逻辑都在 internal/。
- 152 个包合计 203,635 行，与第 2 节规模表一致。

## 深度补充：20 个中小包（逐个读完）

### 18–112 行：纯数据/路径/小工具
- `internal/taskconfig`(18)：只存会话级 provider/model/effort/workspace，凭据来自目录；`config.go:12 Clone`。被 runtime/codex|dsh、im 用。
- `internal/taskmeta`(52)：`metadata.go:16 Set` 写 task_id/attempt（空则清键）；`:40 Attempt` 兼容 int/float64/json.Number；worklease/im/api 房间任务用。
- `internal/agentworkspace`(18)：`list.go:8` 三个函数直通 filebrowse；template、api/agent_workspace 用。
- `internal/assets`(13)：`defaults.go:8` 旧符号 "MG" 归一为 `avatar/manager.png`。
- `internal/version`(18)：`version.go:13 Current`，ldflags 注入，空回退 dev。
- `internal/runtimeassets`(30)：`host_cli.go:13` 取 exe 同目录 `csgclaw-cli(.exe)`，**缺失也返回路径**以便显式失败。
- `internal/desktop`(77)：协议 v1；`contract.go:29` 校验 instanceID≥16 / token≥43，`:55 Ready` 仅接受 `http://127.0.0.1:port`；仅 cli/serve 用。
- `internal/identity`(84)：`agent.go:8` manager/u-*→agent-*；`names.go:15` 昵称 ≤64 rune、首尾须字母数字。
- `internal/utils`(50)：`maps.go` 三个 map 克隆/浅嵌套/覆盖工具，**空输入返 nil**（调用方易踩）。

### 100–410 行：选择/资源/模型
- `internal/resourcequery`(112)：`query.go:44 Match` 是**子序列模糊匹配而非子串**；`:59 Select` 校验 mode/size、按 scope+names 哈希出 revision（不符→ErrChanged）、游标 base64{After,Revision}、`:86` 防整数溢出。
- `internal/conversationresource`(410)：`service.go:45 List`（skill 走引擎 SkillPage；MCP+App 合并后交 resourcequery 分页）、`:112 Resolve`（仅 codex/dsh）、`:194 appSummaries`（llm-wiki→知识库）；`input.go:63` 上限 16 引用、`:92` 兼容 use-skill、`:139 PrepareInput` 校验 version/agentID。坑：App 用 map 取值，缺键得零值不报错。
- `internal/agentmanager`(198)：`service.go:24` 确保 manager；`:62 GitHubPRReview.Run` 是 **not implemented 桩**；`connectors.go:52` 默认策略仅 manager+GitHub/GitLab，`:89` 15 分钟租约（GitLab 缺 base URL 报错，token 类型 bearer/private-token）。
- `internal/codexmodel`(106)：`catalog.go:23` 生成 Codex 模型条目（modelcap 推理档、context window、compact 阈值 95%），mimo-v2.6 强制 code_mode_only+freeform。
- `internal/modelusage`(186)：`usage.go:78 Parse` 多别名、total≥i+o 且重算 input=total-output，cache/reasoning 为子集；`:136 Valid`、`:140 Add`、`:150 Sub`、`:161 Responses`；`observer.go:10` ctx 回调。
- `internal/modelpreset`(159)：`catalog.go:59 Catalog` 深拷贝 17 厂商预设、`:76` 填 ProtocolURLs 优先 responses；`transports.go` 推导各厂 anthropic 端点、`MatchesBaseURL` 区分内置地址与自带网关。

### 237–600 行：文件/工作区/指令/配置
- `internal/utils/filebrowse`(600)：`os.OpenRoot` + 逐段 Lstat **拒符号链接**；`:17 List` 递归、`:144 ReadFile`（非 UTF-8 标 Binary）、`:178/:245` FS 版供嵌入模板；`open.go:52` 打开后再 Stat 二次校验；`archive.go:17` ZIP 上限 maxBytes / 1 万条目 / Store 不压缩 / 禁符号链接。
- `internal/runtime/conversationconfig`(279)：`adapter.go:12` 容量 1 的 channel **串行同 Agent 的 Run/Reset**，`:65 Compact` 忙则 busy；`settings.go` DeepEqual 判断已应用；`legacy.go:14` 迁移 task-sessions 到 agent home（marker、冲突即报错、跳过 .lock）；`WriteAtomic` 临时文件+rename。坑：Prepare 在 Run 内同步执行，阻塞同 Agent 后续 turn。
- `internal/runtime/instructions`(274)：`renderer.go:70` 组装受管片段（extra_context 不可信/图片视频发布/房间附件/资源选择/技能路由/manager 连接器/Agent MCP/Extensions）并替换 CLI 路径；`:27` 反向抽取 AGENTS.md 用户指令；`:203` 模板错误直接 panic。`conversation.go:11 StandingInstructions`、`identity.go:7` 以 JSON 输出身份。
- `internal/runtime/workspace`(237)：`workspace.go:40` 覆盖复制（拒符号链接、相对路径校验、mode|0200）、`:44 EnsureEmbeddedWorkspace` 落 instructions/skills/memories、`:76` 建 projects 挂载点，空目录报 errWorkspaceEmpty；`input.go:13 OpenInput`。

### 测试基础设施
- `internal/sandbox/sandboxtest`(294)：全内存假实现（Provider/Runtime/Instance 带 Func 钩子 + 调用记录）；Create 生成 `box-<name>` 并以 ID 与 name 双键存储，Remove 双删。
- `internal/agentengine/enginetest`(2,665)：`memory_client.go:117 MemoryClient` 是并发安全的假 `agentengine.Interface`（agents/conversations/extensions/files），支持 TurnBehavior 注入、TurnCall/Resolution 记录、admission/取消/reset/交互策略、完成轮缓存 1024；`contract.go:21 RunInterfaceContract` 约 20 个子测试（技能摘要按需、必需扩展阻塞就绪、生命周期与密钥脱敏、幂等重试、取消、reset、交互策略）；`interaction_contract.go` 覆盖 detached 问答与重放。
