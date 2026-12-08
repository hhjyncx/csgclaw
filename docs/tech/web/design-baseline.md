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

### Stage 2: Review loop (2–3 days; later)

Lightweight version (preferred): no reviewer subagent. Use the checklist and screenshots from
Stage 3 as the acceptance artifact and let the manager self-review for two weeks before deciding
whether automation is worth it.

Full version (optional, depends on orchestration): worker delivers, manager starts a review turn,
and the checklist decides pass or reject. This needs task-level multi-turn handoff, which the
current single-active-turn model does not provide cheaply, so it is a separate project.

### Stage 4: Workflow documentation (0.5 day)

`docs/tech/web/design-workflow.md` in English and Chinese: design handoff, implementation, and
acceptance, including commands, examples, and common rejection reasons.

## Technical decisions

1. Screenshots use `msedge --headless=new --screenshot=... --window-size=... file:///...`, falling
   back to `chrome`. If no browser is available, the gate degrades to checklist-only with a
   warning.
2. stylelint ships with the skill and is enabled per project with `pnpm add -D stylelint` plus
   `npx stylelint`. It never becomes a required CI step.
3. The starter is a copy source, not a runtime dependency. Pages may only use token variables.
4. Gate output lands in `artifacts/design/<page>/`: `1440.png`, `768.png`, `390.png`, and
   `design-check.md`.
5. Stage 1 and Stage 3 ship in one pull request; Stage 2 and Stage 4 get their own. No core
   `internal/` logic changes.

## Verification checklist

- [ ] The skill is listed and readable by a fresh agent.
- [ ] The starter passes stylelint; deliberate violations are rejected.
- [ ] All three breakpoint screenshots exist and show no horizontal scrolling or clipping.
- [ ] `design-check.md` marks every item pass or fail with evidence.
- [ ] No new build dependency; `go build` and `go test ./...` are unaffected.
- [ ] A newcomer can follow the documentation without asking questions.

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

The skill itself is on `feat/design-baseline-skill` (pull request #11). The Stage 1 and Stage 3
drafts exist locally; this document is the plan of record until they are reviewed and merged.
