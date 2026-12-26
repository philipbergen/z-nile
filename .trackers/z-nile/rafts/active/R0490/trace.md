# Trace: R0490

Commit: a518e47525c0c6c674e176fa10abfacdd5c7d4c8

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0316:P1: z-nile has no written, ordered statement of its goals, so nothing says which objective wins when two conflict. |  |  |  |
| c0316:P2: Only review findings are forced into lessons: a question to a human at any stage, rework, and a design made stale with work lost leave no tracker record and no lesson unless the agent chooses to write one, as on 2026-11-12 when a question about a check's cost during c0256's prep build left neither. |  |  |  |
| c0316:P3: Scope decision (user, 2026-11-13): the wording of the three goals, of "Only the human shortens a check", of the escape kinds and of the measure is the text of `statement.md` in this folder, word for word (the user approved it as the plan of 2026-11-13, with seven rulings quoted there); the design places that text and does not reword it. |  |  |  |
| c0316:S1: z-nile/README.md opens with the three ordered goals, the rule that only the human shortens a required check, and the definition of an escape, and AGENTS.md, zz-rules and the Lessons section every skill shares point to it. |  |  |  |
| c0316:S2: An agent that asks a human anything at any stage (idea, design, implementation, verification or merge) first records the question in the tracker as a file in the work's folder, naming its stage and, for a design question, whether the idea could have settled it and why. |  |  |  |
| c0316:S3: A stop for a human answer (z-work step 5, the dispatcher's question stops) is only possible through that recorded question, so a question asked during implementation, verification or merge always leaves a record. |  |  |  |
| c0316:S4: `./zn lessons --uncovered` lists every escape kind that has no harvest entry: review findings against an earlier stage, recorded questions, a stop of a started raft, a redesign after approval, a defect issue naming what it reworks, and a design made stale with work lost. |  |  |  |
| c0316:S5: `./zn land` refuses work that has an escape with no harvest entry, where an entry names the stage that should have caught it and a lesson, or `one-off: <reason>`. |  |  |  |
| c0316:S6: The stage's adversarial reviewer (zz-review) challenges every "not avoidable" verdict and every `one-off`, and also fails the review when the work's history shows a question to a human or a shortened required check with no recorded question. |  |  |  |
| c0316:S7: zz-stats reports escapes per stage, with a target of zero after a merge, and keeps the 20% rework figure as history. |  |  |  |
| c0316:S8: The first lesson is recorded with it: an agent that asked the human does not go on with its own recommendation when the answer decides whether a required check runs. |  |  |  |
| c0316:AC1: README, AGENTS.md, skills, template, and the first lesson carry the statement, pointers, and rules (`z-nile/README.md` has `## Goals` directly above `## Intent` with `statement.md`'s wording verbatim plus order/mapping sentences; `AGENTS.md`, `zz-rules`, `zz-review`, `zz-stats`, `z-idea`, `z-stop`, `z-ready`, `z-work.md`, and `templates/issue/doc.md` carry their anchor texts; non-retired first lesson under `z-nile/skills/zz-rules/lessons/` covers `c0256` skipped required check with `recurs:`). |  |  |  |
| c0316:AC2: `harvest.md` accepts escape entries (`- escape redesign/stop/rework <n> (erred <skill>[, upstream <skill>]): ...` including `upkeep:` only on `redesign`), derives finding stage from `c0136`'s `Erred:`/`Upstream:` lines, counts only `approval.md` rows whose hash differs from the previous row, fails closed on `stops: abc` and unparseable `approval.md`, and `./zn lessons --check` enforces validity (including `reworks:` ids and `untracked` sentinel). |  |  |  |
| c0316:AC3: `./zn lessons --uncovered` prints unharvested findings first and then unharvested escapes (byte-for-byte identical to findings-only output when no escapes exist), and `./zn lessons --escapes` prints unharvested escapes only. |  |  |  |
| c0316:AC4: `./zn status <id> prepared`, `stagegate`, and `./zn done <R>` refuse unharvested findings/escapes, defects missing `reworks:`, and unparseable `harvest.md`/`approval.md`, and allow harvesting a final-review finding (and its lesson) in `<raftDir>/harvest.md` after `trace.md` is sealed without staling the trace. |  |  |  |
| c0316:AC5: `./zn stop <R>` of a started raft increments `stops:` and sets `stopped_tip:` only when the top layer tip changed (unchanged-tip re-stop leaves `stops:` alone with no escape notice), `./zn ready <R>` and `./zn work next` refuse unharvested stops and accept them once harvested on `main` (without voiding `grouped:`), and `./zn land` accepts `reworks:` on captures. |  |  |  |
| c0316:AC6: `./zn metrics` prints the `Escapes:` grid (including diagonal and `not harvested` row, excluding `upkeep:`, done-only by default and `--include-active` for all) before the `Rework =` lines, and marks the 20% target as history while keeping `OVER 20% TARGET`. |  |  |  |
| c0316:AC7: existing Go package tests and promoted docs/lessons/metrics specs stay green. |  |  |  |
| c0316:AC8: None. |  |  |  |
| c0316:AC9: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/internal/cmd/cli/flags.go |  |
| z-nile/go/internal/cmd/deliveryutil/harvest.go |  |
| z-nile/go/internal/cmd/deliveryutil/harvest_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go |  |
| z-nile/go/internal/cmd/done/done.go |  |
| z-nile/go/internal/cmd/done/guards_test.go |  |
| z-nile/go/internal/cmd/guardutil/guardutil_test.go |  |
| z-nile/go/internal/cmd/guardutil/layergit.go |  |
| z-nile/go/internal/cmd/land/scope.go |  |
| z-nile/go/internal/cmd/metrics/escapes.go |  |
| z-nile/go/internal/cmd/metrics/metrics.go |  |
| z-nile/go/internal/cmd/spendutil/rework.go |  |
| z-nile/go/internal/cmd/stagegate/stagegate.go |  |
| z-nile/go/internal/cmd/stateutil/publish.go |  |
| z-nile/go/internal/cmd/stateutil/raiseguard_test.go |  |
| z-nile/go/internal/cmd/stateutil/render.go |  |
| z-nile/go/internal/cmd/stateutil/stophelper.go |  |
| z-nile/go/internal/cmd/status/status.go |  |
| z-nile/go/internal/cmd/trace/trace.go |  |
| z-nile/go/internal/cmd/trace/trace_test.go |  |
| z-nile/go/internal/cmd/work/hot.go |  |
| z-nile/go/internal/cmd/work/workread.go |  |
| z-nile/go/internal/publish/guard.go |  |
| z-nile/go/internal/publish/publish_test.go |  |
| z-nile/go/internal/trackerstate/bindvet.go |  |
| z-nile/go/internal/trackerstate/bindvet_test.go |  |
