# 07 internal/mcp + internal/skill —— 工具接入与技能生态

> 覆盖 `internal/mcp`（9 文件 2,329 行）、`internal/mcpschema`（492）、`internal/opencsgmcp`（263）、`internal/skill` 及 11 个子包（约 6,073 行），另含 `knowledgebase`(781)、`slashcommand`(226)。约 **9.8k 行**。

## 1. MCP（Model Context Protocol）接入

### 1.1 配置模型

- 根键 `mcpServers`（`mcp/model.go:12`），每项 `command` 或 `url` **二选一**，`enabled` 必填 bool，另有 `args/env/headers/startup_timeout/tool_timeout_sec`；headers 名必须是合法 HTTP token（`mcpschema/mcp_servers.go`）。
- 落盘在 localstore 的 state 段（`store.go:11`）；全局 `serverDocumentMu` 串行化"读-改-写"，写前 `SanitizePersistedServers`（剔除运行时字段）。
- `NormalizeMCPServers` + `NewServerID/display_name`（`mcpschema`）做统一规范化，避免到处手写。

### 1.2 传输

| 形态 | 实现 |
|---|---|
| stdio | `exec.Command` + env/cwd |
| sse | `SSEClientTransport` |
| http / streamable | `StreamableClientTransport`（`MaxRetries=-1`） |

`remote.go` 把所有"远端"统一转成 streamable-http，屏蔽上游差异。

### 1.3 探测（probe）

连接 → `initialize` → `tools/list`（上限 1000 工具 / 100 页），超时 30s（启动）/ 60s（调用）；**错误信息里的 token 会被打码**；gateway/marketplace 用 `lockOrigin` 锁 origin 禁止重定向。

### 1.4 可用性缓存

`availability.go`：TTL 30s/10s、10 个 worker；缓存键 hash 剔除展示字段（display_name/description 变化不触发重新探测——这是坑，见 §5）。

### 1.5 marketplace 与 file-bridge

- `marketplace_runtime.go` 反代 `/api/v1/opencsg-marketplace-mcp/`（HMAC 绑定 agent+server），转发 tools/resources/prompts 与 tools 变更通知。
- **file-bridge**：不在 mcp 包内——`api/mcp_file_bridge.go:36` + `opencsgmcp/gateway.go:235-247`。最小 JSON-RPC；`FileBridgeToken` 把 server token 限到"单 agent + 单 server"；把运行时传来的 base64 文件转成 gateway 文件绑定调用（≤10MiB）；**运行时永远看不到 CSGHub 凭据**。

## 2. 技能体系（skill 及子包）

### 2.1 目录布局

```
<skillsRoot>/<slug>/SKILL.md
<skillsRoot>/.skillhub-lock.json        # installstate：已装记录
<skillsRoot>/.discovered-skills.json    # discovery：引用式注册
<skillsRoot>/.builtin-*                  # builtin journal
```

### 2.2 子包职责

| 子包 | 职责 |
|---|---|
| `skillpath` | 合法相对路径/ID 校验 + 替换保护（防 `..` 穿越） |
| `local` | SKILL.md 读写、List/Delete/Import/Preview；**归档 ≤64MiB** |
| `installstate` | `.skillhub-lock.json` + Record；Update 先记后改、Reconcile 先改后记；WorkerInstall 冲突需哈希确认；builtin journal 回滚 |
| `remote` | AgenticHub：tree + blob 现场拼 zip、release 解析（不整仓下载） |
| `discovery` | 引用式注册 9 个外部工具目录（深度 ≤6、预算 20,000 条目） |
| `catalog` | 搜索短路：installed → global → site → public(skills.sh) |
| `system` | 内嵌 3 个系统技能并默认装入 runtime |
| `builtin` | 9 个包按 manifest sha256 幂等同步，**只升级未被用户改动的** |
| `state` | `Enabled` 缺省 true + DirectoryDigest/ManagedSkill 计算 |

### 2.3 生命周期

```
发现(List+Sync，仅全局根扫外部目录) → 安装(锁内 staging→解压→记录→rename；远程先 5s probe)
→ 激活(system/builtin 默认 + state.Enabled) → 更新(Check/Preview/Apply，仅同源可替换发布版)
→ 删除(全局 discovered 仅 Ignore；其余删记录 + RemoveAll)
```

**崩溃安全**：安装走 staging + journal，失败/崩溃可回滚；`builtin` 用 sha256 判断"是否用户改过"，从而只升级原封未动的内置技能。

## 3. knowledgebase 与 slashcommand

- `knowledgebase`：封装 `llmwiki`；认证走 `LoadConnection`（登录态回退 `CSGHUB_TOKEN`）；仅 `mcp_status=ready` 且 readiness 空/ready 可用；持久化存**脱敏快照**，运行时改写成本地 `/api/v1/knowledge-bases/{contentID}/mcp`。
- `slashcommand`：解析 XML ` <slash-command name arg>`；name 正则 `^[A-Za-z][A-Za-z0-9_-]{0,63}$`、arg ≤256B 单 token；内建 `use-skill`、`new`。

## 4. 关键设计流程

1. 建 Agent 前对 **managed MCP** 强校验可用性，不可用即跳过（fail-open 到"少一个工具"而非阻塞创建）。
2. 远程 MCP 安装：先探测后落库，离线即失败——这是明确的取舍。
3. 托管凭据一律改写成**本地 proxy**：凭据不出主机，运行时只见本地端点。
4. 技能升级走 staging + journal，崩溃可回滚。

## 5. 风险与坑

1. 安装前 5s 探测：离线/慢网环境无法安装远程 MCP（无离线重试队列）。
2. installstate 的"记录与文件"提交顺序相反（Update 先记后改、Reconcile 先改后记），崩溃恢复是难点。
3. `discovery` 会扫描 home 下其他工具目录——隐私边界需注意（只在全局根触发）。
4. 改 `display_name/description` 不触发重新探测（hash 剔除展示字段）。
5. 名称冲突需哈希确认，API 必须把可确认错误暴露给前端，否则用户卡住。
6. 直连 gateway 会泄露凭据，**必须走 file-bridge**；任何绕过它的新代码都是安全回归。
