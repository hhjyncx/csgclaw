# Design Baseline Workflow (Proposed)

Status: proposed. This document defines the delivery workflow for user-visible frontend work in
CSGClaw. It complements the `design-baseline` built-in skill: the skill holds the rules, this
document holds the process around them.

Chinese companion: `design-baseline.zh.md`.

## Problem

Generated pages often carry an "AI-made" look: gradient heroes, glass cards, default grays,
decorative motion, missing interaction states, and broken narrow layouts. The existing skill
states the rules, but nothing verifies that a delivery followed them:

- Rules are advisory; whether an agent read the skill is invisible in the result.
- There is no mechanical gate, so quality review is subjective.
- Deliverables are just code; reviewers get no screenshots or checklist to compare against.
- Default instructions do not route frontend requests to the skill.

## Goals

1. Every user-visible frontend delivery produces `design-check.md` plus 1440/768/390 screenshots.
2. The gate rejects the three most common violations: raw hex/named colors, spacing outside the
   8pt scale, and `!important`.
3. The manager routes frontend requests to the skill, and worker assignments carry the same
    requirement.
4. No new build dependency: screenshots use the system Edge/Chrome in headless mode.
5. Everything is opt-in and non-blocking: `go build` is unaffected, and projects that do not
   enable the gate keep working.

## Layers

| Layer | Location | Purpose | Enforcement |
| --- | --- | --- | --- |
| Skill | `internal/skill/builtin/embed/design-baseline/` | Rules, tokens, component skeletons, prohibitions, review checklist | Read when a request matches |
| Templates | `internal/template/embed/{manager,worker}/*/instructions/AGENTS.md` | Route frontend work to the skill | Default |
| Gate | Skill `assets/stylelint.config.mjs`, `assets/design-gate.sh` | Mechanical checks and breakpoint screenshots | Run at delivery |
| Review | `assets/review-checklist.md`, `design-check.md` | Item-by-item acceptance and rejection evidence | Filled at delivery |
| Docs | `docs/tech/web/` | Workflow, commands, examples | Reference |

Design principles:

- Baseline and style are separate. `design-baseline` owns non-negotiables; `frontend-design` owns
  direction. When they conflict, the baseline wins.
- The skill is self-consistent: the starter page must pass the skill's own stylelint config.
- Evidence over opinion: screenshots, checklist, and gate output decide acceptance.

## Rollout

### Stage 1: Automatic routing (0.5–1 day)

Work:

1. Add a "User-visible front-end work" rule to the manager `AGENTS.md` under Skill Routing, and the
   same rule to the Codex and DSH worker `AGENTS.md` files.
2. Extend the skill description with the trigger vocabulary: page, component, landing page,
   dashboard, report page, admin screen.
3. Add a "how this skill gets triggered" section with the sentence a manager should attach to a
   worker assignment.

Deliverables: three template updates plus a verification note.

Acceptance: a new manager session references the skill on the first frontend request; worker
assignments carry the requirement; no runtime logic changes.

### Stage 3: Gate and starter (1–2 days; start here)

Work:

1. `assets/starter/index.html`: a copyable page skeleton with top bar, main content, and a side
   panel; buttons, fields, alerts, empty state, and status badges already follow the six-state
   rules.
2. `assets/stylelint.config.mjs`: `color-no-hex`, `color-named: never`, spacing limited to
   `0`/`auto`/`var(--space-*)`, `declaration-no-important`, `selector-max-id: 0`, and
   `max-nesting-depth: 3`, with `design-tokens.css` ignored.
3. `assets/design-gate.sh`: one command that validates the page directory, runs stylelint when Node
   is available, screenshots 1440/768/390 with headless Edge/Chrome, and writes
   `design-check.md` with the checklist, screenshot paths, and violations.
4. `SKILL.md`: usage section covering the starter, stylelint, and the gate command.

Deliverables: the three assets, the script, documentation, and a worked example.

Acceptance: deliberate raw hex, off-scale spacing, and `!important` are all rejected; the starter
passes the config; the three screenshots render without layout breaks.

### Stage 2: Review loop (2–3 days; lightweight part shipped)

Lightweight version (shipped): no reviewer subagent. The worker delivers code plus the three
screenshots and `design-check.md` using `assets/delivery-template.md`; the manager accepts or rejects
in two minutes against the gate result, the screenshots and the manual checklist. Rejections use the
template's two-round cap, and `assets/reject-example/` shows a real failing page with its gate output
and rejection note.

Full version (optional, depends on orchestration): worker delivers, manager starts a review turn,
and the checklist decides pass or reject. This needs task-level multi-turn handoff, which the
current single-active-turn model does not provide cheaply, so it is a separate project.

### Stage 4: Workflow documentation (0.5 day; shipped)

`docs/tech/web/design-workflow.md` and `docs/tech/web/design-workflow.zh.md`: handoff,
implementation and acceptance, with commands, deliverables, common rejection reasons and a file
index. `make check-design PAGE=<page.html>` is the repository-level entry point, and the frontend
guide (`docs/tech/web/development.md`) points at the same loop.

## Technical decisions

1. Screenshots use headless Edge/Chrome over CDP (`Target.createTarget` +
   `Emulation.setDeviceMetricsOverride`) so the 390px viewport is real; on Windows a plain
   `--window-size=390,844` is clamped to ~492 CSS px and produces false overflow results. If no
   browser is available, the gate degrades to checklist-only with a warning.
2. stylelint ships with the skill and is enabled per project with `pnpm add -D stylelint` plus
   `npx stylelint`. It never becomes a required CI step.
3. The starter is a copy source, not a runtime dependency. Pages may only use token variables.
4. Gate output lands in `artifacts/design/<page>/`: `1440.png`, `768.png`, `390.png`, and
   `design-check.md`.
5. Stage 1 and Stage 3 ship in one pull request; Stage 2 and Stage 4 get their own. No core
   `internal/` logic changes.
6. Skills installed in the CSGClaw library reach Codex agents through the runtime seed step
   (`codexSkillSeedSources` in `internal/runtime/codex/runtime.go`): `$CODEX_HOME/skills` first,
   then `~/.csgclaw/skills`; dot-directories are skipped, and `.csgclaw-host-skills.json` keeps
   later removals tidy. DSH agents still need a per-agent install.

## Verification checklist

- [x] The skill is listed and readable by a fresh agent — verified in an isolated host profile: a
      new Codex worker received `design-baseline` (files plus manifest entry) at runtime start.
- [x] The starter passes the gate and deliberate violations are rejected — `starter/index.html`
      exits 0; `assets/reject-example/index.html` exits 1 with the expected violation list.
- [x] All three breakpoint screenshots exist and show no horizontal scrolling or clipping — the gate
      captures real 1440/768/390 viewports over CDP; the reject example overflows at 390 by design.
- [x] `design-check.md` marks every automated item pass or fail with counts, and keeps manual items
      unchecked for a human — a failing page can no longer render as passing.
- [ ] stylelint path: the gate prefers stylelint, but this host had no working `npx`; the fallback
      checks ran instead. Re-verify the stylelint branch on a machine with network access.
- [x] No new build dependency — `go build ./...` passes; the only failing builtin test is the
      pre-existing `office.soffice` Python import, which also fails on `main`.
- [x] A newcomer can follow the documentation — `design-workflow.md` / `.zh.md` cover handoff,
      implementation, acceptance, commands and rejection reasons.

## Risks

| Risk | Impact | Mitigation |
| --- | --- | --- |
| No Edge/Chrome, or headless is blocked | No screenshots | Gate degrades to checklist only; manual screenshots |
| Projects without Node cannot run stylelint | Gate unavailable | Opt-in per project; standalone checker as fallback |
| Template wording changes model behavior | Prompt drift | Defaults only; revert the pull request if needed |
| Stage 2 orchestration exceeds estimates | Schedule risk | Ship the lightweight version; full version separately |

## Schedule

| Day | Work | Output |
| --- | --- | --- |
| 1 | Stage 3: starter, stylelint, gate example | Copyable skeleton, gate script, example screenshots |
| 2 | Stage 1: template rules and routing verification | Template updates, verification note |
| 3 | Lightweight Stage 2: checklist and screenshots in delivery | Delivery template, rejection example |
| 4 | Stage 4: workflow documentation | `design-workflow.md` |

## Current state

Drafted on `feat/design-gate` (stacked on `feat/design-baseline-skill`, pull request #12).

- **Stage 1 (routing)** — implemented: the manager, Codex worker and DSH worker `AGENTS.md` templates
  route every user-visible deliverable to the skill's hard rules and delivery checklist;
  `internal/template/embed/manager_basics_test.go` keeps the three templates in sync.
- **Stage 3 (gate + starter)** — implemented inside the skill: `assets/design-gate.sh` runs the
  component checks (or the stylelint fallback), captures 1440/768/390 screenshots over CDP and writes
  `design-check.md`; `assets/starter/index.html` is the minimal page. The starter passes and a
  deliberate violation fails with the expected list.
- **Stage 2 (lightweight acceptance)** — implemented as documentation and examples inside the skill:
  `assets/delivery-template.md` defines the worker delivery reply, the manager's three-step acceptance
  pass and the rejection note with a two-round cap; `assets/reject-example/` is a deliberately
  non-compliant page with its real gate output. The gate's report now marks automated checks
  dynamically and adds an off-scale type-size check, so a failing page cannot look like it passed.
- **Mounting (Codex agents)** — fixed here: the Codex runtime seeds agent homes from the CSGClaw skill
  library (`~/.csgclaw/skills`) in addition to `$CODEX_HOME/skills`. Verified in an isolated host
  profile: a freshly created Codex worker received `design-baseline` (manifest and files). DSH agents
  still need a per-agent install.
- **Stage 4 (workflow docs)** — implemented: `design-workflow.md` / `design-workflow.zh.md`, the
  `make check-design` target, a pointer from `development.md`, and `artifacts/` in `.gitignore`.
- **Still open** — running the gate inside real model-driven work (needs a live model) and the full
  manager-handoff review loop. A CI gate is optional and deliberately not added: the repository has no
  page-build pipeline, so the gate stays a local `make check-design` step until one exists.
