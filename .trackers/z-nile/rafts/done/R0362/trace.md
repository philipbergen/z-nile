# Trace: R0362

Commit: 63bce3eee411542f8878bc778ce85824f98cac53

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0693:P1: Narrow promoted specs (d0518/watch-passed-tripwire.spec.luau, c0594/golden-dispatch__tripwire-main.txt, c0594/port_cases_run_test.go, d0537/pr-merged-fallback.spec.luau, f0612/bind-vet.spec.luau, f0618/ac6_dispatch_test.go, plus porttest live mirrors) so unverified external origin/main pushes accept either tripwire (exit 5) or paused-main (exit 6) ahead of d0591; child-escape, rewritten-main, and own-target checks stay strictly tripwire exit 5 | .trackers/z-nile/issues/active/c0693/c0693.md:28 | .trackers/z-nile/issues/active/c0693/check.sh:128 | z-nile/go/internal/porttest/port_cases_run_test.go:15 |
| c0693:AC1: `c0594` and `porttest` twins (`port_cases_run_test.go` and `golden-dispatch__tripwire-main.txt`) match byte-for-byte, `golden-dispatch__tripwire-main.txt` keeps `exit 5` and `"outcome": "tripwire"` with exactly 3 `<TRIPWIRE_MAIN_DETAIL>` placeholders normalized from only the pre-`d0591` `main has ...` and post-`d0591` `HEAD moved ...` messages, `golden-dispatch__tripwire.txt` is untouched, and (while sequestered) only the 8 target files under `tests/acceptance` and `go/internal/porttest` change. | .trackers/z-nile/issues/active/c0693/c0693.md:79 | .trackers/z-nile/issues/active/c0693/check.sh:128 | z-nile/go/internal/porttest/port_cases_run_test.go:456 |
| c0693:AC2: `d0518/watch-passed-tripwire.spec.luau`, `d0537/pr-merged-fallback.spec.luau`, `f0612/bind-vet.spec.luau`, and `f0618/ac6_dispatch_test.go` narrow unverified external pushes to accept exit 5 (`"tripwire"`) or exit 6 (`"paused-main"`), while keeping `TestF0618AC6_DispatchOwnTargetTrips` strictly on `code == 5`, concurrent valid prep rejecting both 5 and 6, and positive/wrapper-refusal checks intact. | .trackers/z-nile/issues/active/c0693/c0693.md:33 | .trackers/z-nile/issues/active/c0693/check.sh:129 | z-nile/tests/acceptance/f0618/ac6_dispatch_test.go:185 |
| c0693:AC3: `gofmt -l`, `go vet ./internal/porttest`, `porttest` and standalone `c0594` `TestPortGolden/dispatch/tripwire-main` (plus `tripwire`), and `f0618` `TestF0618AC6_DispatchOwnTargetTrips` / `TestF0618AC6_DispatchTripwire` pass. | .trackers/z-nile/issues/active/c0693/c0693.md:72 | .trackers/z-nile/issues/active/c0693/check.sh:130 | z-nile/tests/acceptance/c0594/port_cases_run_test.go:456 |
| c0693:AC4: `stylua --check` and `selene` pass on `d0518/watch-passed-tripwire.spec.luau`, `d0537/pr-merged-fallback.spec.luau`, and `f0612/bind-vet.spec.luau`, no `.luau` files exist in `c0693`'s `acceptance/`, and `d0537/pr-merged-fallback.spec.luau` passes at runtime (**Guess (prep) G2**). | .trackers/z-nile/issues/active/c0693/c0693.md:33 | .trackers/z-nile/issues/active/c0693/check.sh:131 | z-nile/tests/acceptance/f0618/ac6_dispatch_test.go:185 (AC4 covers edited Luau specs d0518, d0537, f0612) |
| c0693:AC5: none | .trackers/z-nile/issues/active/c0693/c0693.md:189 (no Judged criteria; placeholder row) | .trackers/z-nile/issues/active/c0693/check.sh:128 (no Judged criteria) | z-nile/go/internal/porttest/port_cases_run_test.go:15 (no Judged criteria; placeholder row) |
| c0693:AC6: none | .trackers/z-nile/issues/active/c0693/c0693.md:192 (no Observed criteria; placeholder row) | .trackers/z-nile/issues/active/c0693/check.sh:128 (no Observed criteria) | z-nile/go/internal/porttest/port_cases_run_test.go:15 (no Observed criteria; placeholder row) |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/porttest/port_cases_run_test.go | c0693:P1, c0693:AC1, c0693:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__tripwire-main.txt | c0693:P1, c0693:AC1, c0693:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__tripwire-main.txt | c0693:P1, c0693:AC1, c0693:AC3 |
| z-nile/tests/acceptance/c0594/port_cases_run_test.go | c0693:P1, c0693:AC1, c0693:AC3 |
| z-nile/tests/acceptance/f0618/ac6_dispatch_test.go | c0693:P1, c0693:AC2, c0693:AC3 |
