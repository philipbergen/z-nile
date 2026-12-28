## 2026-12-27, c0833, step
### Decided and why
- Stopped immediately on red `main` per `zz-execute` Stop conditions and dispatch instructions. Did not edit `z-nile/tests/tooling/live-cli.watch.txt` because it is outside `c0833`'s `Touched modules` and the worker contract forbids touching files outside the raft's scope.
- Left `review3_test.go` and `app_test.go` changes committed on `R0578/1/c0833` because all targeted tests and both `c0833` acceptance criteria pass.

### Done and left
- Done: Claimed and started R0578 on `R0578/1/c0833` (draft PR #1743). Verified red baseline (`zn check c0833`: AC1 FAIL, AC2 PASS). Updated `TestWriteRightAfterShutdown` (`review3_test.go`) and `TestAppKeepsItsPortAcrossRestart` (`app_test.go`) to pass `ZN_LIVE_CALL_BUDGET=20` via `r.znEnv`. Verified `go test -v -run 'TestWriteRightAfterShutdown|TestAppKeepsItsPortAcrossRestart|TestOneShotBudgetEndsAStoppedDaemonCall' ./cmd/znlive/` (all PASS), `go test ./internal/livecmd/...` (PASS), and `zn check c0833` (2/2 PASS).
- Left: Fix red `main` (`z-nile/tests/tooling/live-cli.watch.txt` missing `z-nile/go/internal/cmd/finish/preserve_approval.go` from commit `9d412595e5`, `d0834`), then re-run `z-nile/check.sh --affected`, `zn finish c0833`, Phase 3 whole-raft verification, Phase 4 final review, and Phase 5 `zn done R0578`.

### Key files
- `z-nile/go/cmd/znlive/review3_test.go`
- `z-nile/go/cmd/znlive/app_test.go`
- `z-nile/tests/tooling/live-cli.watch.txt` (red `main` blocker; not edited)
- `z-nile/go/internal/cmd/finish/preserve_approval.go` (added in `9d412595e5` on `origin/main`)

### Tried and failed
- `z-nile/check.sh --affected` failed in `go test (z-nile/go)` (exit 1): `TestLiveSpecsWatchEveryGoSource` failed in both `znile/cmd/znlive` (`watch_test.go:70`) and `znile/internal/modtest` (`twins_test.go:73`) with `live-cli.watch.txt does not name: z-nile/go/internal/cmd/finish/preserve_approval.go`.
