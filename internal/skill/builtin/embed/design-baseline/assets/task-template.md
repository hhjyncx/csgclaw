# 任务描述模板（复制后填空）

## 通用页面任务

```
产出：<页面名>（用户可见，是一次性页面还是长期使用的工具？）
目标用户：<谁在什么场景用>
必须包含：<区块1>、<区块2>、<主操作>
数据来源：<真实数据 / 示例数据，示例数据要像真的>
设计基线：使用 design-baseline 技能；必须通过其 HARD 条款与 assets/review-checklist.md
风格：<可选：如“克制、工具感”，或“叠加 frontend-design 做独特视觉”>
验收：`make check-design PAGE=<page.html>` 通过，且三张截图无横向滚动/裁切
交付物：按 assets/delivery-template.md 回复（代码 + 1440/768/390 截图 + design-check.md + token 说明）
约束：<不要做的事，例如“不要渐变、不要每块都做动画”>
```

## 改版任务

```
目标页：<路径/组件>
现状问题：<具体：留白不均 / 状态混乱 / 移动端溢出 …>
保持不变：<哪些必须不动>
设计基线：design-baseline 技能；只改视觉与状态，不改业务逻辑
验收：`make check-design PAGE=<page.html>` 通过，改动前后三断点截图对比无明显回归
交付物：按 assets/delivery-template.md 回复（改动点清单 + 三断点截图 + design-check.md）
```

## 一句话版（快速任务）

```
按 design-baseline 技能做一个 <页面>，主操作是 <操作>；用 design-gate.sh 生成三断点截图和
design-check.md，按 assets/delivery-template.md 交付。
```

## 交付与打回

- 交付格式：`assets/delivery-template.md`（worker 回复模板 + manager 验收三步）。
- 门禁：`make check-design PAGE=<page.html>`，或直接跑 `assets/design-gate.sh`。
- 打回：见交付模板里的打回条件与文案；同一页面最多两轮。
- 反面示例：`assets/reject-example/`（故意违规的页面 + 真实 FAIL 输出 + 打回文案）。
