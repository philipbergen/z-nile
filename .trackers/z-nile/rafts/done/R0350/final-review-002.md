# Review 002: R0350 (final mode)
Inputs: 7f09d6eab7 (HEAD) / abc1c47dbd (top layer f0663), `git diff bbaacddf3f..HEAD`, `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0350/{final-review-001.md,final-refute-001.md,harvest.md,trace.md}`, `go test -count=1 ./internal/dispatch ./internal/cmd/dispatch ./internal/cmd/board ./internal/cmd/work ./internal/cmd/query` (PASS), `go vet` & `go run ./cmd/sigguard .` (PASS), `gofmt -l` (clean), `ZN_PROOF_CACHE=off ./zn check f0663` (5/5 PASS), `./zn trace R0350 --check` (ok)

## Round 1 resolution
- **F2** (fixed, verified): `z-nile/go/internal/dispatch/chain.go:306` exempts `done == "z-run"` in `movedNothing` only when `f.ReadyToFinish && (len(f.Unapproved) > 0 || !slices.Contains(f.AutoMerge, GateRun))`, and `TestAwaitingOutcomesAndMovedNothing` in `z-nile/go/internal/dispatch/dispatch_test.go` covers all three cases (unapproved -> `ExitGate`/`awaiting-approval`, approved without `auto_merge` `run` -> `ExitGate`/`awaiting-land`, approved with `auto_merge` `run` and `PR == nil` -> `ExitFailure`).
- **F3** (fixed, verified): Permanent `t.Parallel()` unit tests were added in `z-nile/go/internal/dispatch/dispatch_test.go`, `z-nile/go/internal/cmd/dispatch/run_test.go`, `z-nile/go/internal/cmd/work/work_test.go`, and `z-nile/go/internal/cmd/query/rounds_test.go` (all passing under `go test -count=1`), `z-nile/go/internal/trackerfmt/rounds.go` is recorded in `f0663.md` `### Touched modules`, and `trace.md` accounts for all new test files (`./zn trace R0350 --check` passes).
- **F4** (fixed, verified): `z-nile/go/internal/cmd/dispatch/finish.go:96-98` fails closed when `len(members) == 0`, computes `query.PartsOf` once per member before the `rework.md` check (lines 152–155), and computes `query.ApprovalStanding` once when `hasApproval` is true (lines 171–174).
- **F1** (refuted, re-raised below): Sequestration remains violated in `origin/main...HEAD`; a reviewer cannot waive the sequestration guard, so F1 is re-raised for human ruling at this settling round.

### F1 [high] Sequestered acceptance spec `finish_status_test.go` remains modified in `origin/main...HEAD` (re-raised from `final-review-001` F1)
Where: `.trackers/z-nile/issues/active/f0663/acceptance/finish_status_test.go`
Evidence: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` still reports `M .trackers/z-nile/issues/active/f0663/acceptance/finish_status_test.go` (+29/-10 lines across 7 fixture edits from commits `04b5627e40`, `4c3c5e4225`, and `e6327b0c91`). In `final-refute-001.md`, the author refuted F1 because reverting the 7 fixture fixes breaks `./zn check f0663` (AC2 and AC3) against the valid implementation, and explicitly requested a human ruling.
Critique: Under `zz-review` Code mode item 2 (Sequestration), any non-rename change to a sequestered acceptance file is a **high** finding that a reviewer cannot waive—even when the edits fix genuine fixture bugs in `origin/main`'s spec and commit `04b5627e40` notes 3 of the 7 edits as owner-authorized.
Consequences: Leaving this finding unruled would bypass the sequestration boundary without explicit human sign-off on all 7 edits; conversely, reverting `finish_status_test.go` without re-prepping `f0663` leaves `./zn check f0663` red. Because round 2 is the settling round for a `risk: normal` raft, re-raising F1 routes the decision cleanly to `## Open to the human`.
Recommendation: escalate to the user: record `- final-review-002 F1: ...` under `## Open to the human` in `R0350.md` for an explicit human ruling between (a) accepting all 7 fixture fixes in `.trackers/z-nile/issues/active/f0663/acceptance/finish_status_test.go` (3 in `04b5627e40` plus 4 in `4c3c5e4225` and `e6327b0c91`) in this PR, or (b) reverting `finish_status_test.go` to `origin/main` and re-prepping `f0663`.
Erred: zz-execute
Upstream: z-design

## Judged criteria (final mode)
none

Verdict: changes
