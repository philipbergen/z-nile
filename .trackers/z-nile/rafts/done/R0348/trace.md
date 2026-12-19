# Trace: R0348

Commit: bbddf0d287ec69d72c1ec0547a15dcf05bacdf70

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0697:P1: `d0646` (commit `d032c275c3`, "Linux go test compat", landed in `R0316`) updated `z-nile/go/internal/porttest/port_golden_test.go:215` from `sh` to `bash` without updating its promoted copy `z-nile/tests/acceptance/c0594/port_golden_test.go:215`. That breaks `c0594`'s byte-identity rule and blocks `R0332` (`c0633`), whose AC1 requires both files to be byte-identical *and* each to equal its `origin/main` base plus only `c0633`'s two mask insertions. | .trackers/z-nile/issues/active/c0697/c0697.md:32 | .trackers/z-nile/issues/active/c0697/check.sh:72 (runs TestAC1_SyncedBashAndExactDiff) | z-nile/tests/acceptance/c0594/port_golden_test.go:215 |
| c0697:S1: Update `z-nile/tests/acceptance/c0594/port_golden_test.go:215` from `sh` to `bash` so both copies are byte-identical again on `origin/main`, unblocking `R0332` (`c0633`). | .trackers/z-nile/issues/active/c0697/c0697.md:32 | .trackers/z-nile/issues/active/c0697/check.sh:72 (runs TestAC1_SyncedBashAndExactDiff) | z-nile/tests/acceptance/c0594/port_golden_test.go:215 |
| c0697:AC1: `z-nile/tests/acceptance/c0594/port_golden_test.go` uses `bash "$FAKE_DIR/script.sh"` (not `sh "$FAKE_DIR/script.sh"`) in its `script)` branch, is byte-identical to `z-nile/go/internal/porttest/port_golden_test.go` while sequestered, and (while sequestered) is the only changed file under `z-nile/tests/acceptance/c0594` and `z-nile/go/internal/porttest` with only line 215 changed (`+1 -1`) relative to `merge-base HEAD origin/main`. | .trackers/z-nile/issues/active/c0697/c0697.md:40 | .trackers/z-nile/issues/active/c0697/check.sh:72 (runs TestAC1_SyncedBashAndExactDiff) | z-nile/tests/acceptance/c0594/port_golden_test.go:215 |
| c0697:AC2: `z-nile/tests/acceptance/c0594/port_golden_test.go` and `acceptance/*.go` are `gofmt`-clean with no `.luau` files in `acceptance/`, the standalone `c0594` Go files compile (`go test -c`) and pass `go vet`, and `TestPortGolden/dispatch/questions` passes on the standalone copy under `pickman_signal_jail` while sequestered. | .trackers/z-nile/issues/active/c0697/c0697.md:42 | .trackers/z-nile/issues/active/c0697/check.sh:73 (runs TestAC2_StandaloneHygiene and standalone TestPortGolden/dispatch/questions) | z-nile/tests/acceptance/c0594/port_golden_test.go:215 |
| c0697:AC3: none | .trackers/z-nile/issues/active/c0697/c0697.md:97 (not a criterion; Judged section is none) | .trackers/z-nile/issues/active/c0697/check.sh:72 (not a criterion; Judged section is none) | z-nile/tests/acceptance/c0594/port_golden_test.go:215 (not a criterion; Judged section is none) |
| c0697:AC4: none | .trackers/z-nile/issues/active/c0697/c0697.md:100 (not a criterion; Observed section is none) | .trackers/z-nile/issues/active/c0697/check.sh:73 (not a criterion; Observed section is none) | z-nile/tests/acceptance/c0594/port_golden_test.go:215 (not a criterion; Observed section is none) |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/c0594/port_golden_test.go | c0697:P1, c0697:S1, c0697:AC1, c0697:AC2 |
