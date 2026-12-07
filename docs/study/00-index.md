# 00 索引 —— CSGClaw 全仓库学习分卷

> 仓库：https://github.com/hhjyncx/csgclaw （浅克隆，单 commit `58fe861`）
> 规模（实测非测试 Go）：**874 文件 / 203,635 行 / 152 包**；测试 763 文件 / 190,473 行；Go 合计 394,108 行。
> Web：`web/packages/app/src` 1,543 文件 + `csgclaw-ui` 83 文件。

## 怎么读

| 想了解 | 先读 | 再读 |
| --- | --- | --- |
| 一句话看懂项目 | 根目录 `csgclaw-学习报告.md` 第 1–2 节 | 本目录 01 |
| Agent 怎么跑起来 | 01（Engine） | 02（Codex/DSH） |
| 一次用户消息的全链路 | 03（API/SSE）→ 01 → 02 | 12/13（通道） |
| 多 Agent 协作 | 04（IM/participant）、05（team/task） | 01 §6（线程） |
| 前端怎么组织 | 14 | 03 |
| 部署/升级/迁移 | 09、11 | 09b |
| 某个包是干什么的 | 10（152 包目录） | 对应分卷 |

## 分卷

| 卷 | 主题 | 覆盖（非测试 LOC） |
| --- | --- | --- |
| 01 | Agent Engine：契约、生命周期、admission、交互、事件序列 | 2,931 + contract 1,734 + lifecycle 229 + registry 82 + agents 16,677 |
| 02 | Runtime 适配器：Codex app-server 与 DSH ACP | 15,812 + 4,608 + runtime 875 及子包 |
| 03 | API 层：路由、鉴权、SSE 会话流、各 handler | 30,857 |
| 04 | IM / participant / agentsession / activity | 9,986 + 2,667 + 327 + 691 |
| 05 | team / taskcore / roomtask / worklease / scheduledtask / agenttask | 6,082 + 2,208 + 1,742 + 1,209 + 924 + 361 |
| 06 | apps / template | 6,719 + 4,713 |
| 07 | mcp / mcpschema / opencsgmcp / skill 全系 / kb / slashcommand | 2,329 + 492 + 263 + 4,517 + 781 + 226 |
| 08 | llm / modelprovider / modelcap / modelusage / codexmodel / modelpreset / diagnostics | 4,107 + 3,284 + 418 + 186 + 106 + 159 + 3,725 |
| 09 | config / migrations / retiredclaws / upgrade / auth / connectors / connectorcli / feedback / onboard / identity | 2,404 + 54 + 1,445 + 2,740 + 1,487 + 1,304 + 1,371 + 596 + 513 + 84 |
| 09b | sandbox 全系 / browser / localstore / processgroup / utils / apitypes / apiclient / agentmemory | 2,772 + 1,273 + 748 + 253 + 50 + 1,717 + 1,292 + 1,513 + 小包 |
| 10 | **152 个包逐一说明**（LOC/文件数/职责，按 LOC 降序） | 全部 |
| 11 | server / app / cmd / cli 全系 | 1,093 + 118 + 697 + 454 + 2,337 + 8.5k |
| 12 | channel/feishu 全链路 | 12,200 |
| 13 | channel/csgclaw + relay + connectorcli | 12,200 |
| 14 | Web 前端（数据层/会话/工作台/Agent 页/共享包/工具链） | 前端 11k 行 TSX 精读 |
| 15 | **文件级覆盖索引**：874 个非测试 Go 文件 → 分卷（自动生成，可复算） | 874 文件 / 203,635 行 |
| 16 | 桌面端 Electron：主/预加载进程、Go sidecar 契约、IPC、安全、Forge 打包 | desktop 86 文件 / src 3.9k 行 TS |
| 17 | 构建、发布与安装：build/fetch-codex-cli、release.yml、桌面发布脚本、install、Dockerfile | scripts 6.9k 行 + 6 workflows + Dockerfile |

## 已核实的修正（早期假设 → 实测）

1. `internal/channel` **没有 `Channel` 接口**，只有传输无关的契约类型（`Binding/TurnContext/DeliveryIntent`）。
2. `AppsPage` 资源只有 **mcp / cli 两类**，**没有 plugin**（形态差异靠 `kind` 与 payload 表达）。
3. `ComputerPage` **没有文件树/CodeMirror/图片预览**，只有实体头 + 计数 + 运行时区 + Agent 列表。
4. `TeamPage` 组件存在但 **`/teams` 路由实际渲染 AgentOverviewPage**；`/tasks` 被 Navigate 回 `/`（重构残留）。
5. `hooks/useAgentController` 不是聊天控制器，而是 **Agent/Team CRUD 控制器**（3,477 行）；聊天在 `useConversationController`。
6. `web/static-dist` 当前**未构建**（只有 `.gitkeep`），`internal/server/ui.go` 无 `index.html` 时返回 503。
7. Tailwind v4 在本仓库**没有 `@theme`**，utility 类基本不生效；样式实际靠 CSS Modules + `--csgclaw-ui-*` 变量 + `tokens.css`。
8. 前端测试 **341 个文件**（src 137 / tests 204），`csgclaw-ui` 包内 0 测试。

## 证据约定与验证方法

- 每个结论尽量带 `file.go:行号`；行号基于 commit `58fe861`。
- 复现规模：`awk -F'\t' '{loc[$3]+=$1}END{for(k in loc)print loc[k],k}' .study/inventory.tsv | sort -nr`。
- 分卷全部可在仓库内直接对照源码核验；`.study/` 存放统计脚本（`inventory.tsv`、`pkgs-desc.tsv`、`gencatalog.sh`），`git status` 显示它们与 `docs/study/` 均为新增未跟踪文件，未改动任何源码。

## 非 Go 模块的覆盖

| 模块 | 规模 | 覆盖位置 |
| --- | --- | --- |
| `web/packages/app/src` | 1,543 文件（TSX/TS） | 14 卷（数据层/会话/工作台/Agent 页/工具链五段精读） |
| `web/packages/csgclaw-ui` | 83 文件 / 5,894 行 | 14 卷 §6.1 |
| `desktop/`（Electron） | 86 文件；src 约 3.9k 行 | 16 卷 |
| `scripts/` | 33 文件 ≈6.9k 行 | 17 卷 |
| `.github/workflows/` | 6 个 | 17 卷 §3/§7 |
| `Dockerfile` / `Makefile` | 1 + 1 | 17 卷 §1/§6、11 卷 §4 |
| `assets/`、`docs/`、根目录设计文档 | 静态资源与文档 | 仅列为上下文，不逐文件精读（非代码） |
| Go 测试代码 | 763 文件 / 190,473 行 | 09/10/14 卷按主题归纳（评审契约、损坏恢复、前端测试） |

## 覆盖度自证

- `15-file-index.md` 由 `.study/gen_file_index.py` 自动生成：遍历 `internal/ cli/ cmd/ web/` 的全部非 `_test.go` 文件，共 **874 个 / 203,635 行，0 个未归类**，逐行给出所属卷号。
- 重新生成：`python .study/gen_file_index.py`；包级统计：`.study/inventory.tsv`；包职责表：`.study/pkgs-desc.tsv` + `gencatalog.sh`。
- 全部 18 份分卷均在 `docs/study/`，`git status` 只显示 `.study/` 与 `docs/study/` 为新增，**未修改任何源码**。
