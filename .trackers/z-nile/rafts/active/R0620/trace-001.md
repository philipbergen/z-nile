# Trace: R0620

Commit: 1988caf2fc10a88e1be4d1b4754ffd7a071799eb

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0886:P1: Narrow d0855 cap-enforcement cases in z-nile/tests/acceptance/d0855/reopen_epoch_test.go so fixed-only cap refutes are owned by d0882 |  |  |  |
| c0886:AC1: `z-nile/tests/acceptance/d0855/reopen_epoch_test.go` narrows the round-N cap-refusal refutes in `TestD0855AC2_UnreopenedTicketStopsAtRoundThree`, `TestD0855AC3_EpochPinnedAndSecondReopenRebases`, and `TestD0855AC4_ReworkEpochPinnedAndC0161Strict` to non-fixed answers (never `- F1: fixed`) while leaving `TestD0855AC1_ScopeReopenRebasesToRoundFourAndPrepares` unchanged. |  |  |  |
| c0886:AC2: `z-nile/tests/acceptance/d0855/reopen_epoch_test.go` is `gofmt`-clean and all four `d0855` acceptance tests (`TestD0855AC1`..`TestD0855AC4`) pass under `pickman_signal_jail -- go test`. |  |  |  |
| c0886:AC3: none |  |  |  |
| c0886:AC4: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/d0855/reopen_epoch_test.go |  |
