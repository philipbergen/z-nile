# Handoff: R0583

## 2026-12-28, c0833, step

### Decided and why
- Implemented the approved five-file design for `c0833` (test-only edits in `cmd/znlive` and `internal/livecmd`) verbatim after confirming the expected `0/3` red failure on `zn check c0833`.
- Stopped without editing `z-nile/go/internal/livecmd/autostart.go` or `TestOpenURLOutsideCallBudgetAndBounded` after per-layer code review `review-001.md` (`gemini-4-neon-high`) returned `Verdict: changes` with F1 [high] and F2 [medium]. Editing `autostart.go` violates `c0833.md`'s approved Non-goals and `Touched modules`; resolving F2 alone would alter the finished layer patch without closing F1.
- Escalated both findings under `## Open to the human` in `c0833.md` and in `$ZN_DISPATCH_DIR/questions.md`. Did not run `trace-001.md`, final review, or `zn done`.

### Done and left
- Done: started `R0583/1/c0833` (draft PR #1753); applied the 5 approved edits (+7/-6); ran `gofmt -l`, `zn check c0833` (`3/3`), `z-nile/check.sh --project z-nile --affected` (`GATE PASSED (affected)` in `139.0s`), `zn finish c0833` (commit `c6b854989c`), `zn promote-check R0583` (`promote-check OK`), sequestration check (only `A acceptance/watch.txt`), and dispatched/committed `review-001.md` (`Verdict: changes`).
- Left: owner ruling on F1 (`autostart.go` honoring `ZN_LIVE_CALL_BUDGET > startBudget`) and F2 (`TestOpenURLOutsideCallBudgetAndBounded` part 1 hardening), design amendment / re-approval if approved, re-implementation/re-finish of `c0833`, settlement of code review (`review-002` or next raft run), then `trace-001.md`, `final-review-001.md`, `R0583/check.sh`, and landing.

### Key files
- `.trackers/z-nile/issues/active/c0833/c0833.md` (Verification log and `## Open to the human`)
- `.trackers/z-nile/issues/active/c0833/review-001.md` (F1 [high], F2 [medium])
- `.trackers/z-nile/issues/active/c0833/harvest.md`
- `z-nile/go/internal/livecmd/autostart.go:21,136,167,192`
- `z-nile/go/internal/livecmd/client.go:83-90,118-132,221`
- `z-nile/go/internal/livecmd/livecmd_test.go:428-444`
- `z-nile/go/cmd/znlive/znlive_test.go:84`, `review3_test.go:25`, `budget_test.go:27`, `internal/livecmd/notify_test.go:74,80,97`

### Tried and failed
- First `zn check c0833` after edits exited 1 (`2/3`): AC2 failed inside untouched `TestOpenURLOutsideCallBudgetAndBounded` (`FAIL znile/internal/livecmd 4.855s`, no `--- FAIL:` line, consistent with `callBudget()`'s `os.Exit(3)` under `ZN_LIVE_CALL_BUDGET=0.2`). Standalone (`0.54s`) and `-count=5` (`6.753s`) passed; second `zn check c0833` passed `3/3`.
- `review-001.md` ran `ZN_PROOF_CACHE=off zn check c0833` at load `63.30 65.69 64.41`: AC1 failed on `TestWriteRightAfterShutdown` iteration 0 with `the daemon did not answer within 2s` (`autostart.go:192`).
- `zn work next R0583 --one` timed out at 60s (and 30s with `ZN_LIVE=off`); `zn rounds` / `done.go` / `layergit.go` confirmed `layers: reviewed` + `risk: risky` requires per-layer `review-001.md` and then `trace-001.md` + `final-review-001.md`.
- Note: host `data.kalloc.1024` reached `5586682` (above warning `5000000`, below refuse `10000000`; `d0426`).
