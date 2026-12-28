# decisions

## D1 | design | 2026-12-28 | Split stored-status renaming from display-word cleanup
- Trigger: choice
- Choice: Finish display-word cleanup in c0436 and split stored-status renaming (active->reviewing, approval, complete) into a separate risky follow-up ticket.
- Alternatives: A) Display words only forever; B) Rename stored statuses in c0436 now
- Pros: Keeps c0436 small and safe; avoids migrating active rafts/worktrees while preserving the 2026-11-21 intent.
- Cons: Stored status values remain active/done until the follow-up ticket lands.
- Ref: none

## D2 | design | 2026-12-28 | Seven stage names, Ready sub-state label, Landed group, and closed section
- Trigger: choice
- Choice: Confirm idea/design/bundle/code/review/approval/landed, keep Ready as waiting-for-worker column label, rename GROUP_LABEL.done to Landed, and render closed/retired items as closed outside the six Kanban columns.
- Alternatives: B) Strict 7 stages splitting Code/Review/Approval columns; C) Show closed only in CLI lists
- Pros: Preserves Ready waiting-state clarity and keeps closed/retired items visible without widening the board.
- Cons: Retains Ready as a documented non-stage board label.
- Ref: G2

## D3 | design | 2026-12-28 | Keep stored dispatch keys and leave other prepared tickets untouched
- Trigger: choice
- Choice: Keep stored step keys z-ticket/z-run, update user-facing dispatch messages to z-idea/z-code, and leave c0260, c0252, and c0247 untouched with re-prep notes.
- Alternatives: A) Edit c0260/c0252/c0247 contracts in c0436; B) Leave user-facing dispatch messages printing old keys
- Pros: Stops printing old skill names in user-facing output without invalidating other approved contracts or R0093.
- Cons: c0260, c0252, and c0247 need path updates during their own re-prep or execution.
- Ref: G1

## D4 | design | 2026-12-28 | Leave generic last.Step echoes untouched to preserve f0663
- Trigger: assumption
- Choice: Update the five explicit user-facing message templates (unknown step, z-code ended without PR, z-idea made/pushed, no z-code row) and leave chain.go:286-294 generic last.Step echoes unchanged.
- Alternatives: Translate last.Step via SkillName in chain.go:286-294
- Pros: Avoids an extra promoted-spec override in f0663/finish_status_test.go:97.
- Cons: Generic failure lines echoing a raw step key still print z-run/z-ticket.
- Ref: none
