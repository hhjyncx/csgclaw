---
name: design-baseline
description: 用户可见页面的设计基线。产出或修改任何 HTML/前端页面、组件、落地页、仪表盘、报告页时使用：固定配色 token、8pt 间距、语义色、组件六态、交付前三断点截图自检，避免"AI 生成感"。
---

# 设计基线（Design Baseline）

任何**用户可见**的页面/组件交付前都必须满足本基线的硬性条款。本技能只规定"不可妥协的底线"，不规定风格方向；需要独特视觉时叠加 `frontend-design` 技能，但不得违反本基线。

## 何时使用

- 新建或修改 HTML、CSS、React/Vue 组件、落地页、仪表盘、报告页、管理后台；
- 生成可交互原型或演示页；
- 修改 CSGClaw 自带 Web UI（`web/packages/app`）。

## 硬性条款（HARD）

1. **单一强调色**：全站主强调色只有 1 个（`--color-accent`），其余颜色走中性色阶；状态色仅用于状态。
2. **只用 token**：颜色、间距、字号、圆角、阴影一律用 `assets/design-tokens.css` 中的变量；页面内不得出现硬编码 hex/px 间距（例外：1px 边框、百分比布局）。
3. **8pt 间距**：间距只用 4/8/12/16/24/32/48/64。
4. **字阶 5 档**：12/14/16/20/28（大字标题最多再加 40）；行高 1.5 正文、1.25 标题。
5. **语义色**：正文/次要/占位/边框/背景必须用语义 token，不允许"看起来还行"的近似灰。
6. **组件六态**：每个交互元素至少实现 default / hover / focus-visible / active / disabled / loading 中的适用状态，焦点环不可移除。
7. **无装饰**：不加渐变、玻璃拟态、发光、漂浮阴影、图标大礼包；装饰元素若不能表达状态或层级就删掉。
8. **可读性优先**：正文对比度 ≥ 4.5:1；行宽 ≤ 78 字符；16px 正文。
9. **响应式**：至少 1440（桌面）/ 768（平板）/ 390（手机）断点不破版；表格在窄屏转卡片或横向滚动。
10. **交付前自检**：按 `assets/review-checklist.md` 逐项检查，并附 1440/768/390 三张截图；任一 HARD 项不通过必须修完再交付。

## 使用方式

1. 开工前把 `assets/design-tokens.css` 复制进项目的静态资源目录，并在入口 CSS 里 `@import` 一次。
2. 页面骨架可直接以 `assets/starter/index.html` 起步（已按 token 与组件六态写好示例，改文案即可）。
3. 写页面时就用 `assets/stylelint.config.mjs`：禁裸 hex/颜色名、间距只允许 0/auto/`var(--space-*)`、禁 `!important`。
4. 交付前跑机械门禁：

   ```bash
   make check-design PAGE=path/to/page.html     # 在 csgclaw 仓库里
   bash assets/design-gate.sh path/to/page.html # 独立项目里直接跑脚本
   # 产物：artifacts/design/<page>/{1440.png,768.png,390.png,design-check.md}
   ```

   有 Node 时经 CDP 截真实 390px 视口（推荐）；没有 Node 时退回浏览器 `--screenshot`，窄屏可能被浏览器最小窗口宽度裁切，报告里会注明。门禁产物在页面目录的 `artifacts/` 下，记得加入 `.gitignore`。
5. 页面骨架：
   - 桌面：`header`（品牌 + 主导航 + 用户区）→ `main`（最大内容宽 1200px，两侧留白）→ 可选 `aside`；
   - 移动：nav 收进菜单，主操作按钮固定在可视区底部之上。
6. 组件从最小集合开始：按钮（primary/secondary/ghost/danger）、输入框、选择、表格、卡片、空态、加载骨架、提示条（info/success/warn/error）。
7. 空态/错误态必须写文案，不允许只放一个图标或无内容白屏。
8. 按 `assets/delivery-template.md` 的格式交付：代码 + 三张截图 + `design-check.md` + 使用了哪些 token + 页面分块 + 未过项。

## 禁止清单（出现即打回）

- 紫色/蓝色渐变 hero、玻璃卡片、霓虹描边；
- 默认字体 + 默认灰色 + 教程式三卡片；
- 每个区块都做"进入动画"、每张卡片都有 hover 位移；
- 标题里给单个词加斜体/变色来"活跃气氛"（frontend-design 明确列为 AI 痕迹）；
- 无内容的装饰性数字（01/02/03）当序号用；
- 加载中只放一句"加载中…"而没有骨架或进度；
- 表单无 label、无错误提示、无禁用态。

## 交付与验收

**Worker**：按 `assets/delivery-template.md` 回复，缺任一项视为未交付。

**Manager / 验收人**（2 分钟）：

1. 看 `design-check.md`：结果是 **通过 / PASS**，自动检查项没有 `[ ]`；
2. 看三张截图：1440 / 768 / 390 都在，无横向滚动、无裁切；390 下主操作仍在首屏；
3. 对照 `assets/review-checklist.md` 人工项：空态/错误态文案、焦点态、对比度。

任一不过即打回，打回文案见 `assets/delivery-template.md`；同一页面最多两轮，第二轮仍不过时退回到
最小可用版本（只保留主操作与必要信息）。

反面示例见 `assets/reject-example/`：一个故意违规的页面、门禁的真实 FAIL 输出与打回文案。

## 任务描述模板（可直接粘进任务）

```
产出：<页面名>（用户可见）
目标用户：<谁>
必须包含：<区块1>、<区块2>、<主操作>
设计基线：使用 design-baseline 技能，必须通过其 HARD 条款与自检清单；
交付物：页面代码 + design-gate 的 1440/768/390 三张截图与 design-check.md + 自检结果（哪几项通过/未过）。
```

更多模板见 `assets/task-template.md`。

## 与前台设计技能的关系

- 本技能 = 底线（token、间距、语义色、六态、自检）；
- `frontend-design` = 风格方向（主题、字体、版面取舍）；
- 两者冲突时：底线优先。

## 安装与到达方式

- 从 Web UI「技能」页安装到本地技能库（`~/.csgclaw/skills`）；Codex 的 manager/worker 在运行时
  启动时会把该库里的技能同步进各自的 `CODEX_HOME/skills`，无需再单独安装。
- DSH agent 目前仍按“安装到该 agent”的方式生效，需要在安装时选择目标 agent。
