# Trace: R0578

Commit: 175df931945f1378862d89ea83e6cdcfb8dbd752

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0833:P1: Harden TestWriteRightAfterShutdown and 2s znlive/livecmd test timeouts against full-suite CPU load | .trackers/z-nile/issues/active/c0833/c0833.md:34 (partial: covers only 2 tests; omits `stopAutostarted`, other `cmd/znlive` `r.zn` callers, and `internal/livecmd` 2s timeouts) | .trackers/z-nile/issues/active/c0833/check.sh:10 (vacuous file-wide `grep -q`; no `go test` run) | z-nile/go/cmd/znlive/review3_test.go:167, z-nile/go/cmd/znlive/app_test.go:319 |
| c0833:AC1: `TestWriteRightAfterShutdown` and `TestAppKeepsItsPortAcrossRestart` pass `ZN_LIVE_CALL_BUDGET=20` via `r.znEnv` instead of relying on the 2s default. | .trackers/z-nile/issues/active/c0833/c0833.md:36 | .trackers/z-nile/issues/active/c0833/check.sh:10 (vacuous `grep -q` only; passes on partial/comment edit) | z-nile/go/cmd/znlive/review3_test.go:167, z-nile/go/cmd/znlive/app_test.go:319 |
| c0833:AC2: `z-nile/go/cmd/znlive/budget_test.go` still runs `TestOneShotBudgetEndsAStoppedDaemonCall` against the 2s default and `z-nile/go/internal/livecmd/client.go` still defaults `callBudget()` to `2 * time.Second`. | .trackers/z-nile/issues/active/c0833/c0833.md:35 | .trackers/z-nile/issues/active/c0833/check.sh:12 (`grep -q` only) | z-nile/go/cmd/znlive/review3_test.go:167, z-nile/go/cmd/znlive/app_test.go:319 (budget passed per-call instead of modifying r.env() or callBudget()) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/znlive/app_test.go | c0833:P1, c0833:AC1 |
| z-nile/go/cmd/znlive/review3_test.go | c0833:P1, c0833:AC1 |
