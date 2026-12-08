# 设计交付流程

用户可见页面从需求到验收怎么走。操作细节以内置 `design-baseline` 技能为准，本页是给使用者的短指南。

## 三个阶段

1. **交底**：需求方按 `assets/task-template.md` 填任务（页面、受众、区块、主操作、数据、约束）；
   worker 确认基线：token、硬条款、交付格式。
2. **实现**：从 `assets/starter/index.html` 与 `assets/design-tokens.css` 起步，或改造现有页面。
   全程遵守 `SKILL.md` 的硬条款，不要等最后才跑门禁。
3. **验收**：worker 按 `assets/delivery-template.md` 回复；manager 按下文三步验。通过即收，
   不通过就按打回文案退回。

## 命令

```bash
# 在仓库根目录（需要 bash；Windows 用 Git Bash/MSYS）
make check-design PAGE=web/packages/app/public/prototypes/example.html

# 独立项目里直接跑脚本
bash assets/design-gate.sh path/to/page.html [outdir]
```

门禁产物在 `artifacts/design/<page>/{1440.png,768.png,390.png,design-check.md}`，`artifacts/` 已忽略。
退出码 0 表示自动检查通过，1 表示至少一条硬条款失败。

## 验收（两分钟）

1. 门禁结论是 **通过 / PASS**，`design-check.md` 没有未勾选的自动检查项；
2. 三张截图都在；无横向滚动、裁切、遮挡；390 下主操作仍在首屏；
3. 人工项填好：空态/错误态文案、焦点态、对比度。

打回条件：门禁失败、缺截图、首屏无主操作、空态/错误态没有文案、出现禁止清单里的模式
（渐变 hero、玻璃卡片、装饰性 01/02/03、无 label 表单）。打回文案与“两轮上限”在
`assets/delivery-template.md`。

## 交付物

- 被评审那一版的代码（或页面 URL）；
- 与代码同一版生成的 `1440.png`、`768.png`、`390.png`；
- 同一时间戳的 `design-check.md`，外加 token 清单与页面分块。

## 常见打回原因

- 三张截图是同一张桌面截图缩放出来的，不是真实 768/390 视口；
- `design-check.md` 是上一版的残留；
- 裸 hex、`!important`、不在 8pt 网格的间距或不在五档的字号；
- 默认字体栈、默认灰、三卡片教程式布局；
- 到处进入动画，或 `outline: none` 且没有可见焦点环。

## 文件在哪

| 需要 | 路径 |
| --- | --- |
| 硬条款、用法、禁止清单 | `internal/skill/builtin/embed/design-baseline/SKILL.md` |
| 任务模板 | `assets/task-template.md` |
| 交付与打回模板 | `assets/delivery-template.md` |
| 人工检查清单 | `assets/review-checklist.md` |
| 门禁、starter、token | `assets/design-gate.sh`、`assets/starter/`、`assets/design-tokens.css` |
| 反面示例 | `assets/reject-example/` |
| 落地计划与决策 | `docs/tech/web/design-baseline.md` |
| 前端验证规则 | `docs/tech/web/development.md` |
