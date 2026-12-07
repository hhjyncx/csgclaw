# 09 配置、迁移、升级、鉴权、连接器 —— 运维面

> 覆盖 `internal/config`(8 文件 2,404)、`migrations`+`retiredclaws`(1,499)、`upgrade`(15 文件 2,740)、`auth`(3 文件 1,487)、`connectors`(3 文件 1,304)、`connectorcli`(7 文件 1,371)、`feedback`(596)、`onboard`(513)、`identity`(84)。约 **12k 行**。

## 1. config（`config.go:17`）

```go
Config { Server, Models/LLM, Model, Bootstrap, Sandbox, Hub, Skill, raw }
```

- `Server`：`listen_addr` 默认 `127.0.0.1:18080`；`access_token` 默认 `your_access_token`（首次启动需引导用户改）；`no_auth`、`show_upgrade`；`deployment_mode=csghub` 时由旧 `[sandbox] provider` 推导。
- `Bootstrap`：默认 `builtin.manager-codex`、`builtin.codex-worker`。
- `Sandbox`：**已退役**，只作为升级时的只读输入（保留结构以便旧配置能加载）。
- `Hub`：默认 builtin + local 两个来源；official 远程在加载时剔除，按需再合成（避免离线环境挂起）。
- `Skill.base_url` 默认 `claw.opencsg.com`。

**加载顺序（`Load:481`）**：逐行手写 TOML 解析 → 补默认值 → 读同目录 `models.json` 覆盖 `[models]`（`ModelsPathForConfigPath`）。**不做 env 整文件覆盖**，只在取值时 `os.Expand` 展开 `$VAR`/`${VAR}`——因此占位符可以原样保存回磁盘，不会把密钥写成明文（`raw` 字段，`config.go:1226`）。遗留段 `[llm]`、`[model]`、`[llm.profiles.*]` 直接报错（`:540`），强制用户迁移。

**保存**：config.toml 0600 / 目录 0755（`:795`），models.json 0600（`models_file.go:85`）；备份 `<config>_backup_<ts>`（`migrations/backup.go:20`，内容相同则复用；失败只 warn，`RewriteConfigBestEffort:43`）。

## 2. migrations/retiredclaws

唯一迁移方向：**退役运行时（openclaw / picoclaw，可带 `_sandbox` 后缀，`agents.go:18`）→ Codex**。

`MigrateAgents` 在 root state 锁下执行：

1. 停止旧沙箱；
2. 导入 MCP、memory、AGENTS.md；
3. runtime 置 `{codex, stopped}` + `desired_state=running`；
4. 删除 box/image/status 字段。

幂等性：每个 root 只做一次兄弟快照，写 receipt 文件；`forced` 时重做；失败保留原 Agent 记录；无变更返回 nil。

## 3. upgrade（2.7k 行）

- 通道：`release` / `beta`；清单来自 `.../csgclaw-desktop/channels/{ch}/downloads.json`（`schema_version=1`）。
- 版本推断：仅 `^v?X.Y.Z$` → release，其余 → beta。
- 资产匹配：`kind=server` + GOOS/GOARCH，semver 比较选最高。
- **完整性**：解包后必须存在根 `csgclaw`、`.csgclaw-bundle.json`、`bin/csgclaw` + `bin/codex`；**SHA256 校验被注释掉，只比较文件大小**（`download.go:118-146`）——这是明确的供应链风险点。
- 替换：旧根 rename 为 `backup.<ts>`，失败可回滚；重启依赖 `server.pid` 与 helper 状态文件；失败态 `failed` / `manual_restart_required`（`error_hints.go:9-21` 给用户可读原因）。

## 4. auth（1.5k 行）

- 站点：`opencsg.com` / `hub.opencsg.com`（stg 同理）。流程 `/sso/login` → `/api/v1/auth/callback`（`api/auth.go:16`）。
- 回调 JWT **只 base64 解 payload、不验签**，必须含 `current_user` 与 `uuid`——依赖会话通道本身的完整性，属于取舍。
- `auth_state` 打包 3 个 base_url、`return_url`、`scion_state`；**query 同名参数会覆盖 state 值**（配合下面的 URL 校验才安全）。
- 防开放重定向：`sanitizeReturnURL` / `sanitizeCallbackURL` 只允许 http(s)、localhost 或同 scheme+host+路径前缀；`portal_url` 必须 https 且与 csghub 同 host；为空报 `auth callback url is required`。
- token 存 state.json `auth.opencsg`；**JWT 过期即未认证，无 refresh**（用户需重新登录）。
- AIGateway `gk_` key 从 `/api/v1/namespaces/{uuid}/apikeys/builtin` 拉取；desktop(electron) 分支只渲染完成页，其余 302 回 `return_url`。

## 5. connectors + connectorcli

- 仅 **github / gitlab**：
  - GitHub：OAuth + PKCE(S256)、state 严格比对、`refresh_token` 刷新；scopes = `repo read:user user:email`；凭据来自 env `CSGCLAW_GITHUB_OAUTH_CLIENT_ID` 等。
  - GitLab：仅 PAT（https + `/user` 校验）；旧 `auth.gitlab_agents` 兼容并在保存时清理。
- 目录（`internal/apps/builtin`）：feishu(lark-cli)、gitlab(mcp)、llm-wiki(mcp)、scion(scn)。
- `connectorcli` spec：`install(version/executable/releases+sha256)`、`authorization_domains`、`status_match`；安装到 `<root>/<version>/bin`，先试预装，128MB 上限，校验清单哈希、跑 `version_args`、检查 skills；client 注入 `CSGCLAW_CLI_OPERATION`、cwd=配置目录、只上报白名单域的 https URL（设备码流程）。

## 6. feedback / onboard / identity

- `feedback`：POST `/api/v1/csgbot/user-feedback`（`problem_module=feature`）；先传图片再传附件，并把 markdown 链接置顶；state `submissions` 段按 `site|account|id`（32 位 hex）幂等；图片与归档（zip/7z/gzip/tar/rar）**嗅探类型**，展开上限 256MB。
- `onboard`：`EnsureState/DetectState` 以五项 Complete 判定完成；需迁移时走 `RewriteConfigBestEffort` + 回执；manager 参与者按 channel CSGClaw 建。
- `identity`：`agent-` 前缀归一（manager/u-manager → agent-manager）；mention 名 ≤64 rune、字符限字母数字/`._-`、首尾必须字母或数字。

## 7. 风险清单（本卷最重要）

1. **升级 SHA256 校验被注释**，只比大小 → 供应链攻击面（应恢复并强制）。
2. **JWT 不验签**：安全性完全依赖 HTTPS 与回调链路，任何能伪造回调的环境都能冒充用户。
3. `auth_state` 可被 query 覆盖：靠 `sanitizeReturnURL` 兜底，但任何新增回跳点必须复用同一校验。
4. 手写 TOML 支持面窄：合法 TOML 也可能被拒（用户困惑），且错误信息不够定位。
5. 迁移**删除 `.boxlite/home` 不可恢复**（无归档）。
6. 升级重启失败只留状态文件，需人工拉起——桌面端没有自动回滚到上一版本的实现。
7. 默认 `access_token=your_access_token`：若用户无脑 `--no-auth` 或直接暴露 listen_addr，等于无鉴权（文档需强提示）。
