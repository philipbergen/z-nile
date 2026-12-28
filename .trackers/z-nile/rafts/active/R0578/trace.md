# Trace: R0578

Commit: 175df931945f1378862d89ea83e6cdcfb8dbd752

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0833:P1: Harden TestWriteRightAfterShutdown and 2s znlive/livecmd test timeouts against full-suite CPU load |  |  |  |
| c0833:AC1: `TestWriteRightAfterShutdown` and `TestAppKeepsItsPortAcrossRestart` pass `ZN_LIVE_CALL_BUDGET=20` via `r.znEnv` instead of relying on the 2s default. |  |  |  |
| c0833:AC2: `z-nile/go/cmd/znlive/budget_test.go` still runs `TestOneShotBudgetEndsAStoppedDaemonCall` against the 2s default and `z-nile/go/internal/livecmd/client.go` still defaults `callBudget()` to `2 * time.Second`. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/znlive/app_test.go |  |
| z-nile/go/cmd/znlive/review3_test.go |  |
