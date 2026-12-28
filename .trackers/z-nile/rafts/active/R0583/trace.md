# Trace: R0583

Commit: 466b1706a519a5253ff84051dabb2732ccf20404

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0833:P1: Harden TestWriteRightAfterShutdown and 2s znlive/livecmd test timeouts against full-suite CPU load |  |  |  |
| c0833:AC1: `(*rig).env()` in `z-nile/go/cmd/znlive/znlive_test.go` and `starter()` in `z-nile/go/cmd/znlive/review3_test.go` set only `ZN_LIVE_CALL_BUDGET=20` (no empty or short override), target functions (`TestWriteRightAfterShutdown`, `TestAppKeepsItsPortAcrossRestart`, `(*rig).stopAutostarted`) do not override `ZN_LIVE_CALL_BUDGET`, and the hardened `cmd/znlive` tests pass. |  |  |  |
| c0833:AC2: Completion waits and the `notified.tsv` poll deadline in `TestRunNotifierOffRequestPathAndFiltered` (`z-nile/go/internal/livecmd/notify_test.go`) are `>= 10s` while negative/non-blocking checks stay `<= 500ms`, `TestMain` (`z-nile/go/internal/livecmd/livecmd_test.go`) calls `os.Setenv("ZN_LIVE_CALL_BUDGET", "20")`, `TestOpenURLOutsideCallBudgetAndBounded` pre-warms `RunLive("app", ...)` before lowering `ZN_LIVE_CALL_BUDGET` to `1.5` (with `1.8s` fake browser sleep and part 2's `2s` bound preserved), and the `internal/livecmd` notifier, client autostart, owner, openURL, pool, and term tests pass. |  |  |  |
| c0833:AC3: Production 2s defaults (`callBudget()` in `client.go`, `startBudget` in `autostart.go`, `dialBudget` in `wire/client.go`) stay unchanged, `autostart.go` honors `ZN_LIVE_CALL_BUDGET > 2s` via `autostartBudget(env)` using last-entry-wins `lookupEnvList` (never `envLookup`) for both `deadline` and the timeout error message, `TestAutostartBudget` passes, and `TestOneShotBudgetEndsAStoppedDaemonCall` (`budget_test.go`) explicitly clears `ZN_LIVE_CALL_BUDGET=` via `r.znEnv` and passes with `TestBudgetIsSettableAndWaitIsExempt`. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/znlive/budget_test.go |  |
| z-nile/go/cmd/znlive/review3_test.go |  |
| z-nile/go/cmd/znlive/znlive_test.go |  |
| z-nile/go/internal/livecmd/autostart.go |  |
| z-nile/go/internal/livecmd/client_autostart_test.go |  |
| z-nile/go/internal/livecmd/livecmd_test.go |  |
| z-nile/go/internal/livecmd/notify_test.go |  |
