# Design Delivery Workflow

How a user-visible page moves from request to accepted delivery. The operational source of truth is
the bundled `design-baseline` skill; this page is the short operator guide.

## Three phases

1. **Handoff** — the requester fills `assets/task-template.md` (page, audience, blocks, main action,
   data, constraints). The worker confirms the baseline: tokens, hard rules, delivery format.
2. **Implementation** — copy `assets/starter/index.html` and `assets/design-tokens.css`, or restyle the
   existing page. Hard rules from `SKILL.md` apply throughout; do not leave the gate to the end.
3. **Acceptance** — the worker replies with `assets/delivery-template.md`; the manager runs the
   three-step check below. Pass closes the task; fail returns a rejection note.

## Commands

```bash
# from the repository root (needs bash; on Windows use Git Bash/MSYS)
make check-design PAGE=web/packages/app/public/prototypes/example.html

# standalone project
bash assets/design-gate.sh path/to/page.html [outdir]
```

The gate writes `artifacts/design/<page>/{1440.png,768.png,390.png,design-check.md}`; `artifacts/` is
git-ignored. Exit code 0 means the automated checks passed, 1 means at least one hard rule failed.

## Acceptance (two minutes)

1. Gate result is **PASS** and `design-check.md` has no unchecked automated item.
2. All three screenshots exist; no horizontal scrolling, clipping or overlap; the main action is still
   above the fold at 390 px.
3. Manual checklist filled: empty/error copy, focus states, contrast.

Reject when the gate fails, a screenshot is missing, the first screen has no main action, empty/error
states have no copy, or a prohibited pattern appears (gradient hero, glass cards, decorative `01/02/03`,
unlabeled form fields). Rejection copy and the two-round cap live in `assets/delivery-template.md`.

## Deliverables

- Code (or the page URL) for the reviewed revision.
- `1440.png`, `768.png`, `390.png` generated from that same revision.
- `design-check.md` with the same timestamp, plus the token list and the block list.

## Common rejections

- Screenshots rescaled from one desktop capture instead of real 768/390 viewports;
- a stale `design-check.md` from the previous revision;
- raw hex colors, `!important`, off-scale spacing or type sizes;
- default font stack, default grays, three-card tutorial layout;
- entering animations everywhere or `outline: none` without a visible focus ring.

## Where things live

| Need | Path |
| --- | --- |
| Hard rules, usage, rejection list | `internal/skill/builtin/embed/design-baseline/SKILL.md` |
| Task template | `assets/task-template.md` |
| Delivery and rejection templates | `assets/delivery-template.md` |
| Manual checklist | `assets/review-checklist.md` |
| Gate, starter, tokens | `assets/design-gate.sh`, `assets/starter/`, `assets/design-tokens.css` |
| Failing example | `assets/reject-example/` |
| Rollout plan and decisions | `docs/tech/web/design-baseline.md` |
| Frontend verification rules | `docs/tech/web/development.md` |
