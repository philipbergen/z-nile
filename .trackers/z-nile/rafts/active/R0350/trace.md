# Trace: R0350

Commit: f6b7e1e16df4eeecedcffea64906016174d29b8b

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0663:P1: Across 53 `questions.md` stops in `.cache/dispatch/`, 18 (34%) are not real questions—they are rafts that are 100% built, green, and `Verdict: approve`, forced to write a fake `questions.md` because headless `dispatch` has no clean status for waiting on human `./zn approve` or `./zn done`. | .trackers/z-nile/issues/active/f0663/f0663.md:29-111 | .trackers/z-nile/issues/active/f0663/check.sh:48 | z-nile/go/internal/dispatch/chain.go:62-98, z-nile/go/internal/cmd/dispatch/finish.go:62-191, z-nile/go/internal/cmd/dispatch/chain.go:156-164, z-nile/go/internal/cmd/dispatch/cmd.go:355-386 |
| f0663:S1: Go only, no Luau: update `z-nile/go/internal/dispatch/prompt.go`, `z-nile/go/internal/cmd/dispatch/`, and `z-nile/skills/zz-execute/SKILL.md` so headless runs exit cleanly with dedicated non-error statuses (`outcome: "awaiting-approval"` / `outcome: "awaiting-land"`) when only human `./zn approve` or `./zn done` remains, displayed clearly by `./zn dispatch status <id>` and `./zn work status`, while keeping `questions.md` strictly for real blocking human decisions. | .trackers/z-nile/issues/active/f0663/f0663.md:29-111 | .trackers/z-nile/issues/active/f0663/check.sh:47-51 | z-nile/go/internal/dispatch/prompt.go:118, z-nile/go/internal/cmd/dispatch/finish.go:62-191, z-nile/go/internal/cmd/dispatch/state.go:292-298, z-nile/go/internal/cmd/work/workwalk.go:1029-1086 |
| f0663:AC1: `internal/dispatch` exports `OutcomeAwaitingApproval` (`"awaiting-approval"`), `OutcomeAwaitingLand` (`"awaiting-land"`), `IsAwaitingOutcome`, `AwaitingApprovalDetail`, and `AwaitingLandDetail`; `Next` prioritizes real stops (`questions.md`, `OpenHuman`, `StagedGate`, `OutcomeTripwire`, non-awaiting errors, `Uncovered`) over awaiting outcomes, treats awaiting outcomes as non-error (skipping `movedNothing` and re-evaluating fresh facts), classifies `ReadyToFinish` with unapproved members as `ExitGate` with `OutcomeAwaitingApproval` (even with `auto_merge` `run` or draft/absent PR) and human-gated `GateRun` as `ExitGate` with `OutcomeAwaitingLand`, and `ranCode` accepts `OutcomeOK` and both awaiting outcomes. | .trackers/z-nile/issues/active/f0663/f0663.md:32-55 | .trackers/z-nile/issues/active/f0663/check.sh:47 | z-nile/go/internal/dispatch/chain.go:62-98, z-nile/go/internal/dispatch/chain.go:213-233, z-nile/go/internal/dispatch/chain.go:284, z-nile/go/internal/dispatch/chain.go:343-388 |
| f0663:AC2: End-to-end `./zn dispatch <R>` and `./zn dispatch z-run <R>` exit `4` with `state.json` `outcome: "awaiting-approval"` (when a member lacks holding approval under `Lands: approved`) or `"awaiting-land"` (when approved and `auto_merge` omits `run`) while keeping `history` attempt `outcome: "ok"`; `./zn dispatch status <R>` prints `status: <outcome> (<detail>)` for awaiting outcomes and prints no extra `status:` line for `"ok"` or `"running"`; real `questions.md`, unruled `## Open to the human`, and `Verdict: changes required` never become awaiting; and moving the raft to `done/` clears awaiting to `"ok"` and flushes pending spend. | .trackers/z-nile/issues/active/f0663/f0663.md:57-89 | .trackers/z-nile/issues/active/f0663/check.sh:48 | z-nile/go/internal/cmd/dispatch/finish.go:62-191, z-nile/go/internal/cmd/dispatch/chain.go:156-164, z-nile/go/internal/cmd/dispatch/chain.go:238-243, z-nile/go/internal/cmd/dispatch/cmd.go:355-386, z-nile/go/internal/cmd/dispatch/state.go:292-298, z-nile/go/internal/trackerfmt/rounds.go:449-451 |
| f0663:AC3: `board.ReadDispatch` reads `.cache/dispatch/<id>/state.json` (`Outcome`, `Questions`), `work.ApplyDispatchOutcomes` attaches `DispatchOutcome` only for active rafts with `IsAwaitingOutcome(outcome)` and no `questions.md`, `work.Status` renders `dispatch: awaiting-approval` (preserving `waits for approval: <ids>` when present) or `dispatch: awaiting-land` only when set, and `./zn work status` end-to-end displays those outcomes while omitting them whenever `questions.md` exists. | .trackers/z-nile/issues/active/f0663/f0663.md:91-101 | .trackers/z-nile/issues/active/f0663/check.sh:49 | z-nile/go/internal/cmd/board/facts.go:46-47, z-nile/go/internal/cmd/work/work.go:90, z-nile/go/internal/cmd/work/workwalk.go:1029-1086, z-nile/go/internal/cmd/work/cmd.go:172-174 |
| f0663:AC4: `dispatch.Prompt` instructs headless runs not to write `questions.md` when only human `./zn approve` or `./zn done` remains (naming `Ready to merge`, `awaiting-approval`, and `awaiting-land`) strictly inside `c0633`'s single-line `<QUESTIONS> ` masked span while preserving `/questions.md\``, `2 to 3 concrete alternatives`, `recommendation`, `, and stop.`, and bytes outside the span; and `z-nile/skills/zz-execute/SKILL.md` documents the same rule in Phase 5 step 6, Phase 6 (keeping `c0117`'s pinned sentence verbatim), and Stop conditions (keeping `c0476`'s section order and `c0467`'s Phase 5 step 5 intact). | .trackers/z-nile/issues/active/f0663/f0663.md:103-111 | .trackers/z-nile/issues/active/f0663/check.sh:50 | z-nile/go/internal/dispatch/prompt.go:118 |
| f0663:AC5: Touched Go packages and acceptance Go files are `gofmt`-clean, `go vet` and `go run ./cmd/sigguard .` pass, `go test -count=1 ./internal/dispatch ./internal/cmd/dispatch ./internal/cmd/board ./internal/cmd/work` passes, and `acceptance/` holds no Luau files. | .trackers/z-nile/issues/active/f0663/f0663.md:312 | .trackers/z-nile/issues/active/f0663/check.sh:51 | z-nile/go/internal/dispatch/dispatch_test.go:69-77 |
| f0663:AC6: none | .trackers/z-nile/issues/active/f0663/f0663.md:315 (vacuous; Judged section is none) | .trackers/z-nile/issues/active/f0663/check.sh:53 (vacuous; no Judged criteria) | z-nile/go/internal/dispatch/chain.go:62 (vacuous; no Judged criteria) |
| f0663:AC7: none | .trackers/z-nile/issues/active/f0663/f0663.md:318 (vacuous; Observed section is none) | .trackers/z-nile/issues/active/f0663/check.sh:53 (vacuous; no Observed criteria) | z-nile/go/internal/dispatch/chain.go:62 (vacuous; no Observed criteria) |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/board/facts.go | f0663:AC3 |
| z-nile/go/internal/cmd/dispatch/chain.go | f0663:P1, f0663:AC2 |
| z-nile/go/internal/cmd/dispatch/cmd.go | f0663:P1, f0663:AC2 |
| z-nile/go/internal/cmd/dispatch/finish.go | f0663:P1, f0663:S1, f0663:AC2 |
| z-nile/go/internal/cmd/dispatch/run_test.go | f0663:AC2 |
| z-nile/go/internal/cmd/dispatch/state.go | f0663:S1, f0663:AC2 |
| z-nile/go/internal/cmd/query/rounds_test.go | f0663:AC2 |
| z-nile/go/internal/cmd/work/cmd.go | f0663:AC3 |
| z-nile/go/internal/cmd/work/work.go | f0663:AC3 |
| z-nile/go/internal/cmd/work/work_test.go | f0663:AC3 |
| z-nile/go/internal/cmd/work/workwalk.go | f0663:S1, f0663:AC3 |
| z-nile/go/internal/dispatch/chain.go | f0663:P1, f0663:AC1 |
| z-nile/go/internal/dispatch/dispatch_test.go | f0663:AC1, f0663:AC5 |
| z-nile/go/internal/dispatch/prompt.go | f0663:S1, f0663:AC4 |
| z-nile/go/internal/trackerfmt/rounds.go | f0663:AC2 |
