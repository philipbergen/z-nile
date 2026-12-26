# Trace: R0490

Commit: 78fc183cf02b6a07235c712a3f653c7577644438

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0316:P1: z-nile has no written, ordered statement of its goals, so nothing says which objective wins when two conflict. | .trackers/z-nile/issues/active/c0316/c0316.md:69 | .trackers/z-nile/issues/active/c0316/check.sh:61 | z-nile/go/internal/cmd/spendutil/rework.go:209 |
| c0316:P2: Only review findings are forced into lessons: a question to a human at any stage, rework, and a design made stale with work lost leave no tracker record and no lesson unless the agent chooses to write one, as on 2026-11-12 when a question about a check's cost during c0256's prep build left neither. | .trackers/z-nile/issues/active/c0316/c0316.md:86 | .trackers/z-nile/issues/active/c0316/check.sh:62 | z-nile/go/internal/cmd/deliveryutil/harvest.go:32 |
| c0316:P3: Scope decision (user, 2026-11-13): the wording of the three goals, of "Only the human shortens a check", of the escape kinds and of the measure is the text of `statement.md` in this folder, word for word (the user approved it as the plan of 2026-11-13, with seven rulings quoted there); the design places that text and does not reword it. | .trackers/z-nile/issues/active/c0316/c0316.md:70 | .trackers/z-nile/issues/active/c0316/check.sh:61 | z-nile/go/internal/cmd/spendutil/rework.go:209 |
| c0316:S1: z-nile/README.md opens with the three ordered goals, the rule that only the human shortens a required check, and the definition of an escape, and AGENTS.md, zz-rules and the Lessons section every skill shares point to it. | .trackers/z-nile/issues/active/c0316/c0316.md:70 | .trackers/z-nile/issues/active/c0316/check.sh:61 | z-nile/go/internal/cmd/stateutil/render.go:148 |
| c0316:S2: An agent that asks a human anything at any stage (idea, design, implementation, verification or merge) first records the question in the tracker as a file in the work's folder, naming its stage and, for a design question, whether the idea could have settled it and why. | .trackers/z-nile/issues/active/c0316/c0316.md:26 | .trackers/z-nile/issues/active/c0316/check.sh:61 | z-nile/go/internal/cmd/deliveryutil/readycheck.go:696 |
| c0316:S3: A stop for a human answer (z-work step 5, the dispatcher's question stops) is only possible through that recorded question, so a question asked during implementation, verification or merge always leaves a record. | .trackers/z-nile/issues/active/c0316/c0316.md:26 | .trackers/z-nile/issues/active/c0316/check.sh:61 | z-nile/go/internal/cmd/deliveryutil/readycheck.go:696 |
| c0316:S4: `./zn lessons --uncovered` lists every escape kind that has no harvest entry: review findings against an earlier stage, recorded questions, a stop of a started raft, a redesign after approval, a defect issue naming what it reworks, and a design made stale with work lost. | .trackers/z-nile/issues/active/c0316/c0316.md:114 | .trackers/z-nile/issues/active/c0316/check.sh:63 | z-nile/go/internal/cmd/cli/flags.go:21 |
| c0316:S5: `./zn land` refuses work that has an escape with no harvest entry, where an entry names the stage that should have caught it and a lesson, or `one-off: <reason>`. | .trackers/z-nile/issues/active/c0316/c0316.md:120 | .trackers/z-nile/issues/active/c0316/check.sh:64 | z-nile/go/internal/cmd/deliveryutil/harvest.go:32 |
| c0316:S6: The stage's adversarial reviewer (zz-review) challenges every "not avoidable" verdict and every `one-off`, and also fails the review when the work's history shows a question to a human or a shortened required check with no recorded question. | .trackers/z-nile/issues/active/c0316/c0316.md:77 | .trackers/z-nile/issues/active/c0316/check.sh:61 | z-nile/go/internal/cmd/deliveryutil/harvest.go:22 |
| c0316:S7: zz-stats reports escapes per stage, with a target of zero after a merge, and keeps the 20% rework figure as history. | .trackers/z-nile/issues/active/c0316/c0316.md:139 | .trackers/z-nile/issues/active/c0316/check.sh:66 | z-nile/go/internal/cmd/metrics/escapes.go:9 |
| c0316:S8: The first lesson is recorded with it: an agent that asked the human does not go on with its own recommendation when the answer decides whether a required check runs. | .trackers/z-nile/issues/active/c0316/c0316.md:84 | .trackers/z-nile/issues/active/c0316/check.sh:61 | z-nile/go/internal/cmd/deliveryutil/harvest.go:22 |
| c0316:AC1: README, AGENTS.md, skills, template, and the first lesson carry the statement, pointers, and rules (`z-nile/README.md` has `## Goals` directly above `## Intent` with `statement.md`'s wording verbatim plus order/mapping sentences; `AGENTS.md`, `zz-rules`, `zz-review`, `zz-stats`, `z-idea`, `z-stop`, `z-ready`, `z-work.md`, and `templates/issue/doc.md` carry their anchor texts; non-retired first lesson under `z-nile/skills/zz-rules/lessons/` covers `c0256` skipped required check with `recurs:`). | .trackers/z-nile/issues/active/c0316/c0316.md:69 | .trackers/z-nile/issues/active/c0316/check.sh:61 | z-nile/go/cmd/zn/main.go:194 |
| c0316:AC2: `harvest.md` accepts escape entries (`- escape redesign/stop/rework <n> (erred <skill>[, upstream <skill>]): ...` including `upkeep:` only on `redesign`), derives finding stage from `c0136`'s `Erred:`/`Upstream:` lines, counts only `approval.md` rows whose hash differs from the previous row, fails closed on `stops: abc` and unparseable `approval.md`, and `./zn lessons --check` enforces validity (including `reworks:` ids and `untracked` sentinel). | .trackers/z-nile/issues/active/c0316/c0316.md:86 | .trackers/z-nile/issues/active/c0316/check.sh:62 | z-nile/go/internal/cmd/deliveryutil/harvest.go:32 |
| c0316:AC3: `./zn lessons --uncovered` prints unharvested findings first and then unharvested escapes (byte-for-byte identical to findings-only output when no escapes exist), and `./zn lessons --escapes` prints unharvested escapes only. | .trackers/z-nile/issues/active/c0316/c0316.md:111 | .trackers/z-nile/issues/active/c0316/check.sh:63 | z-nile/go/internal/cmd/cli/flags.go:21 |
| c0316:AC4: `./zn status <id> prepared`, `stagegate`, and `./zn done <R>` refuse unharvested findings/escapes, defects missing `reworks:`, and unparseable `harvest.md`/`approval.md`, and allow harvesting a final-review finding (and its lesson) in `<raftDir>/harvest.md` after `trace.md` is sealed without staling the trace. | .trackers/z-nile/issues/active/c0316/c0316.md:120 | .trackers/z-nile/issues/active/c0316/check.sh:64 | z-nile/go/internal/cmd/deliveryutil/harvest.go:92 |
| c0316:AC5: `./zn stop <R>` of a started raft increments `stops:` and sets `stopped_tip:` only when the top layer tip changed (unchanged-tip re-stop leaves `stops:` alone with no escape notice), `./zn ready <R>` and `./zn work next` refuse unharvested stops and accept them once harvested on `main` (without voiding `grouped:`), and `./zn land` accepts `reworks:` on captures. | .trackers/z-nile/issues/active/c0316/c0316.md:128 | .trackers/z-nile/issues/active/c0316/check.sh:65 | z-nile/go/internal/cmd/stateutil/stophelper.go:551 |
| c0316:AC6: `./zn metrics` prints the `Escapes:` grid (including diagonal and `not harvested` row, excluding `upkeep:`, done-only by default and `--include-active` for all) before the `Rework =` lines, and marks the 20% target as history while keeping `OVER 20% TARGET`. | .trackers/z-nile/issues/active/c0316/c0316.md:139 | .trackers/z-nile/issues/active/c0316/check.sh:66 | z-nile/go/internal/cmd/metrics/escapes.go:9 |
| c0316:AC7: existing Go package tests and promoted docs/lessons/metrics specs stay green. | .trackers/z-nile/issues/active/c0316/c0316.md:220 | .trackers/z-nile/issues/active/c0316/check.sh:67 | z-nile/go/internal/cmd/done/guards_test.go:35 |
| c0316:AC8: None. | .trackers/z-nile/issues/active/c0316/c0316.md:255 | .trackers/z-nile/issues/active/c0316/check.sh:67 | z-nile/go/internal/cmd/done/guards_test.go:35 |
| c0316:AC9: None. | .trackers/z-nile/issues/active/c0316/c0316.md:258 | .trackers/z-nile/issues/active/c0316/check.sh:67 | z-nile/go/internal/cmd/done/guards_test.go:35 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go | c0316:AC1, c0316:AC3 |
| z-nile/go/internal/cmd/cli/flags.go | c0316:S4, c0316:AC3 |
| z-nile/go/internal/cmd/deliveryutil/harvest.go | c0316:P2, c0316:S5, c0316:S6, c0316:S8, c0316:AC2, c0316:AC4, c0316:AC5 |
| z-nile/go/internal/cmd/deliveryutil/harvest_test.go | c0316:AC4, c0316:AC7 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | c0316:S2, c0316:S3, c0316:S5, c0316:AC5 |
| z-nile/go/internal/cmd/done/done.go | c0316:S5, c0316:AC4 |
| z-nile/go/internal/cmd/done/guards_test.go | c0316:AC7, c0316:AC8, c0316:AC9 |
| z-nile/go/internal/cmd/guardutil/guardutil_test.go | c0316:AC4, c0316:AC7 |
| z-nile/go/internal/cmd/guardutil/layergit.go | c0316:AC4 |
| z-nile/go/internal/cmd/land/scope.go | c0316:AC5 |
| z-nile/go/internal/cmd/metrics/escapes.go | c0316:S7, c0316:AC6 |
| z-nile/go/internal/cmd/metrics/metrics.go | c0316:S7, c0316:AC6 |
| z-nile/go/internal/cmd/spendutil/rework.go | c0316:P1, c0316:P3, c0316:S7, c0316:AC6 |
| z-nile/go/internal/cmd/stagegate/stagegate.go | c0316:S5, c0316:AC4 |
| z-nile/go/internal/cmd/stateutil/publish.go | c0316:AC5 |
| z-nile/go/internal/cmd/stateutil/raiseguard_test.go | c0316:AC5, c0316:AC7 |
| z-nile/go/internal/cmd/stateutil/render.go | c0316:S1, c0316:AC3 |
| z-nile/go/internal/cmd/stateutil/stophelper.go | c0316:AC5 |
| z-nile/go/internal/cmd/status/status.go | c0316:S5, c0316:AC4 |
| z-nile/go/internal/cmd/trace/trace.go | c0316:AC4 |
| z-nile/go/internal/cmd/trace/trace_test.go | c0316:AC4, c0316:AC7 |
| z-nile/go/internal/cmd/work/hot.go | c0316:AC5 |
| z-nile/go/internal/cmd/work/workread.go | c0316:AC5 |
| z-nile/go/internal/publish/guard.go | c0316:AC5 |
| z-nile/go/internal/publish/publish_test.go | c0316:AC5, c0316:AC7 |
| z-nile/go/internal/trackerstate/bindvet.go | c0316:AC4 |
| z-nile/go/internal/trackerstate/bindvet_test.go | c0316:AC4, c0316:AC7 |
