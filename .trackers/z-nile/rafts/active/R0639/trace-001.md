# Trace: R0639

Commit: 4b388b898ca3bfe380b1c725c21d7db110f9f92d

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0321:P1: An agent can ask a human a question during design, implementation, verification or merge without leaving any record in the tracker. |  |  |  |
| c0321:P2: z-work step 5 and the dispatcher's question stops can stop for a human answer without a recorded question. |  |  |  |
| c0321:P3: c0250's escalation.md has no field for the stage of a question, or for whether the idea could have settled a design question. |  |  |  |
| c0321:P4: `./zn lessons --uncovered` does not list a question that is an escape under c0316's statement.md and has no harvest entry. |  |  |  |
| c0321:P5: zz-review neither challenges a "not avoidable" verdict on a design question nor fails a review for a question to a human that has no recorded question. |  |  |  |
| c0321:S1: An agent that asks a human anything during design, implementation, verification or merge first records the question in c0250's escalation.md in the item's folder, whether it asks in chat or through a dispatcher stop. |  |  |  |
| c0321:S2: Every recorded question names its stage. |  |  |  |
| c0321:S3: Every recorded design question also carries an avoidable verdict (whether the idea could have settled it) and the reason. |  |  |  |
| c0321:S4: z-work step 5 and the dispatcher's question stops can stop for a human answer only through that recorded question (`./zn block`). |  |  |  |
| c0321:S5: `./zn lessons --uncovered` lists every recorded question that is an escape under c0316's statement.md and has no harvest entry. |  |  |  |
| c0321:S6: A recorded question counts as an escape when its stage is implementation, verification or merge, when it is a design question with the verdict "avoidable", or when it asks about the cost of a required check. |  |  |  |
| c0321:S7: zz-review challenges every "not avoidable" verdict on a design question. |  |  |  |
| c0321:S8: zz-review fails the review when the work's history shows a question to a human during design, implementation, verification or merge with no recorded question. |  |  |  |
| c0321:AC1: `internal/escalation` enforces closed `Stages` (rejecting `idea`), closed `Avoidables`, `AvoidableReason` on `design`, and `Check cost:` in `Parse`, `Check`, and `Stamp`. |  |  |  |
| c0321:AC2: `zn block` records `Stage:`, `Avoidable:`, `Avoidable reason:`, and `Check cost:` from flags or draft headers (incl. staged `$ZN_STAGE_DIR`) and refuses missing, `idea`, bare main checkout, or mismatched combinations. |  |  |  |
| c0321:AC3: `escalation.IsQuestionEscape` classifies implementation, verification, merge, avoidable design, and check-cost questions as escapes, and `escalation.QuestionNumber` keeps archive numbers stable. |  |  |  |
| c0321:AC4: `lessons` parses `escape question <n>` (refusing `upkeep:`, non-escape, and missing `<n>`), lists uncovered question escapes in `--uncovered` and `--escapes`, avoids retired/copied double-counting, fails closed on unreadable `escalation*.md`, and gates landing via `deliveryutil.HarvestProblem`. |  |  |  |
| c0321:AC5: `internal/dispatch` instructs item steps to record `Stage:`, `Avoidable:`, `Avoidable reason:`, and `Check cost:` via `escalation.md` and `zn block` while keeping `z-ticket` on `questions.md` and `Facts.Questions` for c0256. |  |  |  |
| c0321:AC6: `internal/cmd/dispatch` refuses an item step leaving `questions.md` without blocking (moving it to `questions-refused-1.md`) while captures keep their `questions.md` stop. |  |  |  |
| c0321:AC7: `zz-rules`, `z-work` (byte-identical to `z-work.md`), `z-design`, `zz-execute`, and `zz-review` record the question-escape rules, `- escape question <n>`, `not-avoidable` and check-cost challenges, and unrecorded-question failures while keeping idea-stage questions excluded and c0316/c0667 anchors intact. |  |  |  |
| c0321:AC8: touched Go packages (incl. `cmd/zn` and `internal/handoff`) are gofmt-clean and vet-clean, their tests pass (including f0627 `TestNoteWritersUseTheParts` and `TestDefaultWorkSkill`), and `acceptance/` holds no `.luau` files. |  |  |  |
| c0321:AC9: None. |  |  |  |
| c0321:AC10: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/internal/cmd/audit/audit.go |  |
| z-nile/go/internal/cmd/audit/escalation_stage_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/harvest.go |  |
| z-nile/go/internal/cmd/deliveryutil/question_escape_test.go |  |
| z-nile/go/internal/cmd/dispatch/exchange.go |  |
| z-nile/go/internal/cmd/dispatch/question_escape_test.go |  |
| z-nile/go/internal/cmd/dispatch/run_test.go |  |
| z-nile/go/internal/cmd/escalation/block.go |  |
| z-nile/go/internal/cmd/escalation/edits.go |  |
| z-nile/go/internal/cmd/escalation/stage_block_test.go |  |
| z-nile/go/internal/dispatch/prompt.go |  |
| z-nile/go/internal/dispatch/question_escape_test.go |  |
| z-nile/go/internal/escalation/escalation.go |  |
| z-nile/go/internal/escalation/question_escape_test.go |  |
| z-nile/go/internal/escalation/review_fixes_test.go |  |
| z-nile/go/internal/porttest/port_cases_run_test.go |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__questions.txt |  |
| z-nile/tests/acceptance/c0250/audit_test.go |  |
| z-nile/tests/acceptance/c0250/cli_block_resolve_test.go |  |
| z-nile/tests/acceptance/c0250/dispatch_cli_test.go |  |
| z-nile/tests/acceptance/c0250/escalation_test.go |  |
| z-nile/tests/acceptance/c0250/publish_test.go |  |
| z-nile/tests/acceptance/c0256/dispatch_exchange_test.go |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__questions.txt |  |
| z-nile/tests/acceptance/c0594/port_cases_run_test.go |  |
