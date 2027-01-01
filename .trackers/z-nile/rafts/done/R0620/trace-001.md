# Trace: R0620

Commit: 1988caf2fc10a88e1be4d1b4754ffd7a071799eb

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0886:P1: Narrow d0855 cap-enforcement cases in z-nile/tests/acceptance/d0855/reopen_epoch_test.go so fixed-only cap refutes are owned by d0882 | .trackers/z-nile/issues/active/c0886/c0886.md:56-63 | .trackers/z-nile/issues/active/c0886/check.sh:41 (runs `TestC0886AC1_CapRefutesNarrowedToNonFixed`), .trackers/z-nile/issues/active/c0886/check.sh:42 (runs `TestC0886AC2_D0855AcceptanceSuitePasses`) | z-nile/tests/acceptance/d0855/reopen_epoch_test.go:443-452, z-nile/tests/acceptance/d0855/reopen_epoch_test.go:531-532, z-nile/tests/acceptance/d0855/reopen_epoch_test.go:564-567, z-nile/tests/acceptance/d0855/reopen_epoch_test.go:613-616, z-nile/tests/acceptance/d0855/reopen_epoch_test.go:630 |
| c0886:AC1: `z-nile/tests/acceptance/d0855/reopen_epoch_test.go` narrows the round-N cap-refusal refutes in `TestD0855AC2_UnreopenedTicketStopsAtRoundThree`, `TestD0855AC3_EpochPinnedAndSecondReopenRebases`, and `TestD0855AC4_ReworkEpochPinnedAndC0161Strict` to non-fixed answers (never `- F1: fixed`) while leaving `TestD0855AC1_ScopeReopenRebasesToRoundFourAndPrepares` unchanged. | .trackers/z-nile/issues/active/c0886/c0886.md:56-63 | .trackers/z-nile/issues/active/c0886/check.sh:41 (runs `TestC0886AC1_CapRefutesNarrowedToNonFixed` in `narrow_d0855_cap_spec_test.go`) | z-nile/tests/acceptance/d0855/reopen_epoch_test.go:443-452, z-nile/tests/acceptance/d0855/reopen_epoch_test.go:531-532, z-nile/tests/acceptance/d0855/reopen_epoch_test.go:564-567, z-nile/tests/acceptance/d0855/reopen_epoch_test.go:613-616, z-nile/tests/acceptance/d0855/reopen_epoch_test.go:630 |
| c0886:AC2: `z-nile/tests/acceptance/d0855/reopen_epoch_test.go` is `gofmt`-clean and all four `d0855` acceptance tests (`TestD0855AC1`..`TestD0855AC4`) pass under `pickman_signal_jail -- go test`. | .trackers/z-nile/issues/active/c0886/c0886.md:68 | .trackers/z-nile/issues/active/c0886/check.sh:42 (runs `TestC0886AC2_D0855AcceptanceSuitePasses` in `narrow_d0855_cap_spec_test.go`) | z-nile/tests/acceptance/d0855/reopen_epoch_test.go:443-452, z-nile/tests/acceptance/d0855/reopen_epoch_test.go:531-532, z-nile/tests/acceptance/d0855/reopen_epoch_test.go:564-567, z-nile/tests/acceptance/d0855/reopen_epoch_test.go:613-616, z-nile/tests/acceptance/d0855/reopen_epoch_test.go:630 |
| c0886:AC3: none | .trackers/z-nile/issues/active/c0886/c0886.md:112-113 (not a criterion; placeholder `none` under Judged) | .trackers/z-nile/issues/active/c0886/check.sh:42 (no Judged criteria) | z-nile/tests/acceptance/d0855/reopen_epoch_test.go:443 (no Judged criteria) |
| c0886:AC4: none | .trackers/z-nile/issues/active/c0886/c0886.md:115-116 (not a criterion; placeholder `none` under Observed) | .trackers/z-nile/issues/active/c0886/check.sh:42 (no Observed criteria) | z-nile/tests/acceptance/d0855/reopen_epoch_test.go:443 (no Observed criteria) |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/d0855/reopen_epoch_test.go | c0886:P1, c0886:AC1, c0886:AC2 |
