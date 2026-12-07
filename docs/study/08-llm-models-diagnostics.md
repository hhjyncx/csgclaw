# 08 internal/llm + modelprovider + modelcap + diagnostics

> 覆盖 `internal/llm`（16 文件 4,107 行）、`internal/modelprovider`（14 文件 3,284）、`internal/modelcap`(418)、`modelpreset`(159)、`modelusage`(186)、`codexmodel`(106)、`internal/diagnostics`(19 文件 3,725)。约 **12k 行**。

## 1. internal/llm —— 统一模型网关

### 1.1 入口

```go
Service (service.go:33)
├─ ChatCompletions(:179)
├─ Responses(:211)
└─ ResponsesWebsocket(:241)
```

模型选择链：**task profile → session model → agent profile**（`resolveProfile(:295)`），三级覆盖，缺省回落。

### 1.2 协议适配（核心）

`protocol.go:21 forwardProtocol` 借用 CLIProxyAPI v8 的 translator，在 `chat/completions`、`responses`、`anthropic/messages` 间互转；无法转换返回 **502**；`protocol_chat_responses.go:11` 额外注册 Chat→Responses 补丁。

- 流式：SSE 清洗 `sanitizeResponsesEventStream(:499)`；WebSocket 代理 `proxyResponsesWebsocket(:1919)`；上游不支持 Responses 时降级 `forwardResponsesViaChat(:686)`。
- 重试：`model_request.go:30`，5 次指数退避，上限 30s，**仅对可重放错误**。
- 计费：`OpenCSGBillingURL(:915)` 生成账单链接；上游错误体先 `redactUpstreamLogText(:872)` 脱敏再压缩返回。
- Token 统计：`usage_observer.go:15` 在不改变字节的前提下包装 body，对 SSE 也生效（这是能统计流式 token 的关键）。
- cliproxy：内置子服务，负责 codex/claude_code 的 OAuth 转发（`service.go:61-71`、`agentProfileTarget(:1755)`）；relay 与 llm **无调用关系**（relay 只做社区互联）。

## 2. modelprovider —— provider 目录与可用性

- `CheckService(connection.go:185)`：`GET /models`（Anthropic 游标分页）→ 失败依次回退 manual → preset → documented；**最后必须通过一次真实推理 `probeServiceModel(:468)` 才算可用**。
- `CheckModelProvider` **不在本包**：实际在 `agentengine/agents/model_providers.go:375`，由 `api/model_providers.go:26` 注入（找错包是常见坑）。
- 鉴权按协议：Bearer 或 `x-api-key`（`connection.go:71/96`）。
- 配额：`account_usage.go:44-153`（短 TTL + 后台刷新，含 CSGHub Lite 余额与 opencsg 网关账单）。
- Auto 档位：`auto_routing.go:84` 按可用性与额度注入。
- 配置来源：`config.ModelConfig` + `agent.AgentProfile`。

## 3. modelcap —— 能力推理

- `ForProviderModel(capabilities.go:20)`：
  - **只有 codex** 用精确矩阵 `codexReasoningEfforts(:73)`：剥离日期快照后缀后按模型名档次分组（`low→max`、`none→max` 等）。
  - 其他 provider 一律 `conservativeCapabilities(:53)`，仅当名字命中 `isKnownVisionModel(:45)` 才加 image。
- 上下文窗口：`catalog.go:110/198` 按最长 alias 匹配，默认 **200,000**。
- 合并优先级：`Resolve(metadata.go:54)` = catalog < provider < user。
- 结论：**能力表是硬编码的**，新模型默认"保守可用"（无 reasoning 档位、无 vision）——这是刻意的保守策略，但也意味着新模型要等一次发布才有完整能力。

## 4. modelusage / codexmodel / modelpreset

- `modelusage/usage.go:78 Parse`：兼容 chat / responses / anthropic 三套字段；缺 total 时把 cache 并入 input；`Valid(:136)` 校验三者一致（防上游乱报）。
- `codexmodel/catalog.go:17`：给内置 Codex CLI 生成 `models` 目录 JSON（effort 列表、搜索工具、上下文窗口均取自 modelcap）。
- `modelpreset`：17 个预设 + 多协议 base URL（`transports.go:111`）；`Catalog` 返回深拷贝且**不含凭据**。

## 5. diagnostics —— 观测体系

```go
Store.Begin/Start/End   // diagnostics.go:204/262/302 —— turn 时间线，span ≤2048
ObserveRequest          // details.go:274 —— llm 请求 span，关联 OTel trace
Redact(diagnostics.go:705)      // 展示层脱敏（含截断）
Protect(context.go:125)         // 存档层脱敏（不截断）
Capture(:265)                    // 大对象 → gzip JSONL
ServerLogHandler(logs.go:370)    // stderr + turn journal 双写
```

落盘：

| 内容 | 路径 | 保留 |
|---|---|---|
| 时间线 JSON | `~/.csgclaw/im/diagnostics/<id>.json`（`im/service.go:340`） | — |
| Turn 日志 gzip | `~/.csgclaw/diagnostic-logs/turn-<sha256>.gz`（`serve.go:623`） | 7 天 / 256MB |

## 6. 风险与坑

1. `CheckModelProvider` 在 `agentengine/agents` 而非本包——考古时容易找错。
2. 能力表硬编码模型名，**新模型默认保守**（用户会疑惑"为什么没有 max effort"）。
3. 校验会发一次**真实推理**，可能产生真实计费（UI 需提示）。
4. Chat 回退路径不降级工具语义：带 tools 的请求 fallback 后可能行为不同。
5. 三处预算（诊断/日志/记忆）叠加可超 2GB，磁盘压力大。
6. `diagnostics.Store` 的 dir 为空时纯内存，重启即丢时间线（只适合测试）。
7. 脱敏分两层但规则不同（截断 vs 不截断），新增日志字段须两处都加。
