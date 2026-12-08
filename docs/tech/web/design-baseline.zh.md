# 设计基线工作流（方案稿）

状态：方案稿。本文定义 CSGClaw 中"用户可见前端"的交付流程，是内置技能 `design-baseline` 的流程配套：技能管规则，本文管流程。

英文版：`design-baseline.md`。

## 问题

生成的页面常带"AI 感"：渐变首屏、玻璃卡片、默认灰、装饰性动效、交互状态缺失、窄屏破版。技能里写了规则，但没有任何机制验证交付是否遵守：

- 规则只是提示，模型有没有读技能，结果上看不出来；
- 没有机械门禁，质量评审只能凭感觉；
- 交付物只有代码，评审者没有截图和清单可比对；
- 默认指令不把前端请求路由到技能。

## 目标

1. 每个用户可见的前端交付都产出 `design-check.md` 和 1440/768/390 三张截图。
2. 门禁拦下三类最常见违规：裸 hex/颜色名、8pt 以外的间距、`!important`。
3. manager 把前端请求路由到技能，worker 任务携带同样要求。
4. 不新增构建依赖：截图用系统 Edge/Chrome 无头模式。
5. 全部可选、不阻塞：不影响 `go build`，未启用的项目保持原样。

## 分层

| 层 | 位置 | 作用 | 是否强制 |
| --- | --- | --- | --- |
| 技能 | `internal/skill/builtin/embed/design-baseline/` | 规则、token、组件骨架、禁令、自检清单 | 请求匹配时读取 |
| 模板 | `internal/template/embed/{manager,worker}/*/instructions/AGENTS.md` | 把前端请求路由到技能 | 默认生效 |
| 门禁 | 技能 `assets/stylelint.config.mjs`、`assets/design-gate.sh` | 机械检查与三断点截图 | 交付时运行 |
| 评审 | `assets/review-checklist.md`、`design-check.md` | 逐项验收与打回依据 | 交付时填写 |
| 文档 | `docs/tech/web/` | 流程、命令、示例 | 参考 |

设计原则：

- 底线与风格分离：`design-baseline` 管不可妥协项，`frontend-design` 管风格方向；冲突时底线优先。
- 技能自洽：starter 页面必须通过技能自带的 stylelint 配置。
- 证据优先：以截图、清单、门禁输出判定是否通过，不以模型自述为准。

## 阶段推进

### 阶段 1：自动路由（0.5~1 天）

工作：

1. 在 manager 的 `AGENTS.md`（Skill Routing 下）新增 "User-visible front-end work" 规则，并给 Codex、DSH 两个 worker 的 `AGENTS.md` 加同一条。
2. 技能 description 补齐触发词：页面、组件、落地页、仪表盘、报告页、后台。
3. 在技能里增加"如何被触发"一节，写明 manager 派单时应附带的句子。

交付：三处模板更新 + 验证记录。

验收：新的 manager 会话在首个前端请求里引用技能；worker 任务携带要求；不改运行逻辑。

### 阶段 3：门禁与骨架（1~2 天，先做）

工作：

1. `assets/starter/index.html`：可复制的页面骨架，含顶栏、主内容、同排面板；按钮、输入框、提示、空态、状态徽标已按六态规范写好。
2. `assets/stylelint.config.mjs`：`color-no-hex`、`color-named: never`、间距只允许 `0`/`auto`/`var(--space-*)`、`declaration-no-important`、`selector-max-id: 0`、`max-nesting-depth: 3`，忽略 `design-tokens.css`。
3. `assets/design-gate.sh`：一条命令完成——校验页面目录、有 Node 时跑 stylelint、用无头 Edge/Chrome 截 1440/768/390、写出含清单/截图路径/违规列表的 `design-check.md`。
4. `SKILL.md`：使用方式一节覆盖 starter、stylelint、门禁命令。

交付：三套资产、脚本、文档、示例。

验收：故意写裸 hex、非 8pt 间距、`!important` 都能被拦下；starter 通过配置；三张截图无破版。

### 阶段 2：评审回路（2~3 天，后置）

轻量版（首选）：不建 reviewer 子任务，用阶段 3 的清单与截图作为验收依据，由 manager 自评；观察两周再决定是否自动化。

完整版（可选，依赖编排）：worker 交付后由 manager 起评审轮次，按清单决定通过或打回。这需要任务级多轮交接，当前"单活动轮次"模型改造成本高，单独立项。

### 阶段 4：流程文档（0.5 天）

`docs/tech/web/design-workflow.md`（中英）：设计交接、实现、验收的完整流程，含命令、示例和常见打回原因。

## 技术决策

1. 截图使用 `msedge --headless=new --screenshot=... --window-size=... file:///...`，备选 `chrome`。没有可用浏览器时，门禁降级为只出清单并给出警告。
2. stylelint 随技能分发，项目用 `pnpm add -D stylelint` 加 `npx stylelint` 启用，绝不成为必经 CI 步骤。
3. starter 是复制起点，不是运行时依赖；页面只允许使用 token 变量。
4. 门禁输出统一落在 `artifacts/design/<page>/`：`1440.png`、`768.png`、`390.png`、`design-check.md`。
5. 阶段 1 与阶段 3 合一个 PR，阶段 2、阶段 4 各自独立；不改核心 `internal/` 逻辑。

## 验收清单

- [ ] 新 agent 能列出并读取该技能。
- [ ] starter 通过 stylelint；故意违规会被拦。
- [ ] 三断点截图齐全，无横向滚动或裁切。
- [ ] `design-check.md` 每项标注通过或不通过，并附证据。
- [ ] 不新增构建依赖；`go build` 与 `go test ./...` 不受影响。
- [ ] 新人能照文档独立完成一遍。

## 风险

| 风险 | 影响 | 降级 |
| --- | --- | --- |
| 无 Edge/Chrome，或无头模式被策略禁用 | 无法截图 | 门禁只出清单；人工截图 |
| 项目没有 Node，无法跑 stylelint | 门禁不可用 | 按项目可选启用；独立校验器兜底 |
| 模板措辞改变模型行为 | 提示词漂移 | 只改默认值；必要时回退 PR |
| 阶段 2 编排改造超期 | 排期风险 | 只交付轻量版，完整版另行立项 |

## 排期

| 天 | 工作 | 产出 |
| --- | --- | --- |
| 1 | 阶段 3：starter、stylelint、门禁示例 | 可复制骨架、门禁脚本、示例截图 |
| 2 | 阶段 1：模板规则与路由验证 | 模板更新、验证记录 |
| 3 | 轻量阶段 2：把清单与截图纳入交付 | 交付模板、打回示例 |
| 4 | 阶段 4：流程文档 | `design-workflow.md` |

## 当前状态

技能本体已在 `feat/design-baseline-skill` 分支（PR #11）。阶段 1 与阶段 3 的草稿在本地；在这些内容评审合并之前，本文作为计划基线。
