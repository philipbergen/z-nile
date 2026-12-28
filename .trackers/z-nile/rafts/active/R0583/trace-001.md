# Trace: R0583

Commit: 466b1706a519a5253ff84051dabb2732ccf20404

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0833:P1: Harden TestWriteRightAfterShutdown and 2s znlive/livecmd test timeouts against full-suite CPU load | .trackers/z-nile/issues/active/c0833/c0833.md:47 | .trackers/z-nile/issues/active/c0833/check.sh:42 | z-nile/go/cmd/znlive/znlive_test.go:84, z-nile/go/cmd/znlive/review3_test.go:25, z-nile/go/cmd/znlive/budget_test.go:27, z-nile/go/internal/livecmd/notify_test.go:74, z-nile/go/internal/livecmd/livecmd_test.go:49, z-nile/go/internal/livecmd/autostart.go:128, z-nile/go/internal/livecmd/client_autostart_test.go:280 |
| c0833:AC1: `(*rig).env()` in `z-nile/go/cmd/znlive/znlive_test.go` and `starter()` in `z-nile/go/cmd/znlive/review3_test.go` set only `ZN_LIVE_CALL_BUDGET=20` (no empty or short override), target functions (`TestWriteRightAfterShutdown`, `TestAppKeepsItsPortAcrossRestart`, `(*rig).stopAutostarted`) do not override `ZN_LIVE_CALL_BUDGET`, and the hardened `cmd/znlive` tests pass. | .trackers/z-nile/issues/active/c0833/c0833.md:51 | .trackers/z-nile/issues/active/c0833/check.sh:42 | z-nile/go/cmd/znlive/znlive_test.go:84, z-nile/go/cmd/znlive/review3_test.go:25 |
| c0833:AC2: Completion waits and the `notified.tsv` poll deadline in `TestRunNotifierOffRequestPathAndFiltered` (`z-nile/go/internal/livecmd/notify_test.go`) are `>= 10s` while negative/non-blocking checks stay `<= 500ms`, `TestMain` (`z-nile/go/internal/livecmd/livecmd_test.go`) calls `os.Setenv("ZN_LIVE_CALL_BUDGET", "20")`, `TestOpenURLOutsideCallBudgetAndBounded` pre-warms `RunLive("app", ...)` before lowering `ZN_LIVE_CALL_BUDGET` to `1.5` (with `1.8s` fake browser sleep and part 2's `2s` bound preserved), and the `internal/livecmd` notifier, client autostart, owner, openURL, pool, and term tests pass. | .trackers/z-nile/issues/active/c0833/c0833.md:64 | .trackers/z-nile/issues/active/c0833/check.sh:43 | z-nile/go/internal/livecmd/notify_test.go:74, z-nile/go/internal/livecmd/livecmd_test.go:49, z-nile/go/internal/livecmd/livecmd_test.go:425 |
| c0833:AC3: Production 2s defaults (`callBudget()` in `client.go`, `startBudget` in `autostart.go`, `dialBudget` in `wire/client.go`) stay unchanged, `autostart.go` honors `ZN_LIVE_CALL_BUDGET > 2s` via `autostartBudget(env)` using last-entry-wins `lookupEnvList` (never `envLookup`) for both `deadline` and the timeout error message, `TestAutostartBudget` passes, and `TestOneShotBudgetEndsAStoppedDaemonCall` (`budget_test.go`) explicitly clears `ZN_LIVE_CALL_BUDGET=` via `r.znEnv` and passes with `TestBudgetIsSettableAndWaitIsExempt`. | .trackers/z-nile/issues/active/c0833/c0833.md:79 | .trackers/z-nile/issues/active/c0833/check.sh:44 | z-nile/go/internal/livecmd/autostart.go:128, z-nile/go/internal/livecmd/client_autostart_test.go:280, z-nile/go/cmd/znlive/budget_test.go:27 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/znlive/budget_test.go | c0833:P1, c0833:AC3 |
| z-nile/go/cmd/znlive/review3_test.go | c0833:P1, c0833:AC1 |
| z-nile/go/cmd/znlive/znlive_test.go | c0833:P1, c0833:AC1 |
| z-nile/go/internal/livecmd/autostart.go | c0833:P1, c0833:AC3 |
| z-nile/go/internal/livecmd/client_autostart_test.go | c0833:P1, c0833:AC3 |
| z-nile/go/internal/livecmd/livecmd_test.go | c0833:P1, c0833:AC2 |
| z-nile/go/internal/livecmd/notify_test.go | c0833:P1, c0833:AC2 |
