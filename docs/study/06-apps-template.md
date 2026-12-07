# 06 internal/apps + internal/template —— 应用包与 Hub 模板

> 覆盖 `internal/apps`（25 文件 6,719 行，含 web/ 前端资源）与 `internal/template`（17 文件 4,713 行 + embed），约 **11.5k 行**。这一层回答两个问题：*Agent 能装什么能力包*、*Agent 从什么模板长出来*。

## 1. internal/apps —— 连接器/应用包的安装与绑定

### 1.1 模型

```go
Installation {                       // types.go:113
    InstallationID, ResourceID, AgentID, Kind, Revision,
    Config, Credentials, Tools
}
```

- **两层数据**：*全局资源*（凭据、真实配置）+ *每 Agent 绑定*（只持久化引用与本地意图，密钥留在全局行；内存中 hydrate）。`resources.go:32/51`。
- ResourceID 由 `sha256("app-resource/"+agentID)[:16]` 派生（`resources.go:72`），并**沿用旧 ID** 以稳定工具名（工具名进了提示词，改名等于破坏用户技能）。
- 内置包 `//go:embed builtin`；三种 kind：`plugin | mcp | cli`；包名正则校验 + 技能总量 ≤64MiB（`catalog.go:10`、`package.go:63`）。

### 1.2 安装 / 卸载 / 更新

- `Create(:321)`：先建全局资源，再 `Bind`；重复绑定 → `ErrConflict(resources.go:211)`；同 Agent 内名字唯一且 ≤160B（`service.go:236`）。
- `Delete(service.go:623)`：分 CLI/MCP/资源三条路径清理（进程、配置、文件）。
- 更新带 `expectedUpdatedAt` 乐观锁（`resources.go:458`），防并发覆盖。
- 离线预装：`CSGCLAW_CONNECTOR_PACKAGES_DIR` → 校验 `version` + `skills_commit` → `copyPackageTree`（`cli_install.go:17/48`、`connectorcli/preinstalled.go:14`）。

### 1.3 运行时形态

**没有 node/npm**：连接器要么是 Go 原生二进制，要么是 HTTP MCP。唯一的子进程是 stdio MCP（`exec.Command`，`connector.go:210`）与 `--version` 探测（`connectorcli/install.go:159`）；HTTP MCP 用 `StreamableClientTransport`（`connector.go:170`）。这让"应用"在无 Node 的机器上也能装——与一些竞品的关键差异。

### 1.4 流程

1. 建 CLI 资源 → 绑定 → 安装二进制 → 起子进程 → 把工具投影给 runtime。
2. 更新：乐观锁校验 → 新版本落盘 → 原子切换 → 旧版本清理。
3. 删除：先停进程，再删绑定，最后清全局资源（引用计数）。

## 2. internal/template —— Hub 模板

### 2.1 模型

```go
Template {                            // types.go:18
    UID, Revision, Version("V*"), SourceAgentID, Publications
}
```

- `agent.toml` schema = `agentfile/v1`；`runtime_kind` 仅允许 `codex | dsh`；`runtime_options` 走白名单（`template_manifest.go:114/160`）——**模板不能注入任意 runtime 配置**，这是刻意的安全边界。
- 模板内容 = instructions / skills / memories / mcps。

### 2.2 渲染与版本

- 渲染到临时工作区（`template_layout.go:68`）：AGENTS.md 必需；memory 先暂存；整个工作区 `Temporary=true`，Agent 创建时抽取后删除。
- worker overlay（`worker_overlay.go:15`）：只包含显式字段，`nil` 不覆盖默认——保证"模板默认值 + 用户覆盖"的合并语义可预测。
- 版本：**整树 rename 原子交换** + `.versions/<n>` 快照（`versions.go:125`），`revision = max(...) + 1` 防回退。
- 与 agents 的接口：`resolveTemplateCreateSpecWithService`（`agents/controller.go:1056`）取模板工作区、读 AGENTS.md 后删除、`MemoryPath` 进 `spec.TemplateMemory`；`refreshWorkerTemplate`（`template_refresh.go:41`）用 overlay 刷新已存在 Agent。

### 2.3 发布

`PublishTemplate`：加锁取快照 → 远端批量提交（带重试）→ 记录 Publications（含远端 id/版本），便于后续删除/回滚。

## 3. 依赖关系

两包都只弱依赖 `runtime`，技能链各自独立（`skill/state`、`skill/installstate`、`skill/local`）。apps 另依赖 `connectorcli/localstore/larkcli`；template 另依赖 `apitypes/config/agentworkspace/migrated retiredclaws`。**二者无直接互引**，装配在 agents.Controller 里汇合。

## 4. 风险与坑

1. **路径穿越**：zip 已双重校验（`remote_store.go:481/1121`）；远端解压只防符号链接项，**硬链接未处理**。
2. **版本冲突**：`revision=max+1` 防回退，但 `expectedRevision` 是可选的，调用方易漏传（`service.go:265`）。
3. **并发发布**：`LocalStore.Publish` 未持 `localTemplateReplaceMu`，同名并发发布只靠 rename 兜底（`local_store.go:200`）。
4. **安装竞态**：同一 version 重复安装靠 `.previous` 改名，无锁可竞争（`install.go:43`）。
5. **Windows rename**：失败回滚后 backup 目录残留 staging（`versions.go:230`）。
6. 快照不一致：`DeleteVersion` 先改 json 再 `RemoveAll`，删除失败留孤儿目录（`versions.go:529`）。
7. **凭据分层**：绑定行不含密钥，但全局资源行有——导出/备份 state.json 时要按全局行脱敏。
