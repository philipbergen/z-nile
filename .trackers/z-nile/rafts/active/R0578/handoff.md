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

## 2026-12-27, c0833, step
### Decided and why
- Restacked `R0578` onto `origin/main` (`189a7db494`) after `0179db350d` (`d0834`) fixed the red `main` blocker (`live-cli.watch.txt`).
- Finished `c0833`, passed Phase 3 verification, generated and committed `trace.md`, and ran `zn dispatch zz-review R0578 --mode final`.
- Did not write `final-refute-001.md` or edit `check.sh`/`autostart_test.go`/`znlive_test.go` because `final-review-001.md` returned `Level: risky` and `Verdict: changes` with 3 high findings (`F1`–`F3`) and 1 medium (`F4`), all `Erred: z-design`. Escalated to the human via `questions.md` and `## Open to the human`.

### Done and left
- Done: `zn restack R0578` (exit 0), `zn finish c0833` (exit 0, `gate wall time: 25.2s`), `bash R0578/check.sh` (3/3 RC PASS), `zn promote-check R0578` (OK), sequestration check clean, `decisions.md` marked no interesting choices, `trace.md` committed (`3fc0b8aa7c`), pushed to `origin/R0578/1/c0833`, `final-review-001.md` committed.
- Left: Human decision in `questions.md` (likely `zn stop R0578` to release `c0833` back to design at `risk: risky`, fix `F1`–`F4`, then re-ready and re-execute).

### Key files
- `.trackers/z-nile/rafts/active/R0578/final-review-001.md` (Verdict: changes, Level: risky)
- `.trackers/z-nile/issues/active/c0833/c0833.md` (`## Open to the human` updated)
- `.trackers/z-nile/issues/active/c0833/check.sh` (sequestered; flagged vacuous in F3)
- `z-nile/go/cmd/znlive/review3_test.go`, `z-nile/go/cmd/znlive/app_test.go` (current layer edits)
- `z-nile/go/cmd/znlive/autostart_test.go`, `z-nile/go/cmd/znlive/znlive_test.go`, `z-nile/go/internal/livecmd/notify_test.go` (flagged in F1/F2)

### Tried and failed
- Initial `zn finish c0833` failed before restacking because the branch forked before `0179db350d` (`d0834`). Resolved by `zn restack R0578`.
- `final-review-001.md` rejected the unreviewed `normal` design (3 high, 1 medium, `Level: risky`).
