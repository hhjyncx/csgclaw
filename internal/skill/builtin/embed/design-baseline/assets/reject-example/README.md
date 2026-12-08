# 反面示例：会被打回的页面

`index.html` 是一个故意违反 design-baseline 硬条款的页面，用来演示门禁的真实失败输出，
以及 manager 该怎样打回。它**不能**作为任何页面的起点。

## 它违反了哪些条款

- 紫色→蓝色渐变 hero（禁止清单第 1 条）；
- 玻璃卡片：`backdrop-filter` + 半透明边框 + 大阴影（禁止清单第 1 条）；
- 默认字体栈 + 默认灰（禁止清单第 2 条）；
- 教程式三卡片（禁止清单第 2 条）；
- 装饰性 01/02/03（禁止清单第 5 条）；
- 裸 hex 颜色、`!important`、13px 字号（硬条款：token-only、五档字阶）；
- 390 断点横向溢出（`min-width: 480px`）。

## 门禁真实输出

```text
$ bash assets/design-gate.sh assets/reject-example/index.html /tmp/reject-check
note: stylelint unavailable (rc=2); falling back to built-in checks
gate: 不通过 / FAIL
- raw color: 6:    color: #111111;
- raw color: 12:    background: linear-gradient(135deg, #7c3aed 0%, #2563eb 100%);
- raw color: 34:    background: #2563eb;
- !important: 27:  .num { font-size: 13px; color: #9ca3af !important; letter-spacing: 0.2em; }
- off-scale spacing: 32:    padding: 10px 18px;
- off-scale type: 27:  .num { font-size: 13px; color: #9ca3af !important; letter-spacing: 0.2em; }
- off-scale type: 36:    font-size: 13px;
```

`design-check.md` 的自动检查项全部 `[ ]`，三张截图里 390 明显溢出。

## 打回文案

```md
打回：任务工作台首页，第 1 轮

未过项：
1. 门禁：裸 hex 9 处、!important 1 处、13px 字号 4 处（见 design-check.md）；
2. 截图：390.png 右侧内容被裁切，出现横向滚动；
3. 人工：渐变 hero、玻璃卡片、装饰性 01/02/03 属于禁止清单；
4. 人工：主操作“立即开始”在 390 断点首屏不可见。

请改用 assets/starter/index.html 的结构与 token 重做，再用 design-gate.sh 重新生成三张
截图与 design-check.md 后交付。
```
