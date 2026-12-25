# Trace: R0481

Commit: 5ca6f56f185bfea449608da56eeb9eba0c37069f

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0772:P1: Repeatedly during `z-design` (observed on `f0423`, `d0768`, `f0420`, and several other Go-acceptance tickets), the generated sequestered `check.sh` verifies Go test output with `grep -qE -- "^--- PASS: ${want#^}" "$log"` while passing a `^Test...$` pattern anchored with a trailing `$` into `go test -run "$want"`. | .trackers/z-nile/issues/active/c0772/c0772.md:36 | .trackers/z-nile/issues/active/c0772/check.sh:38 | z-nile/go/internal/cmd/checkdesign/checkdesign.go:596 |
| c0772:P2: Because `go test -v` prints `--- PASS: TestName (0.12s)` with the duration after the test name, `^--- PASS: TestName$` never matches any passing test line. Since `./zn check-design` (and `./zn status <id> prepared`) does not reject this broken regex pattern, the bug slips past `z-design` into `active/` and forces an expensive `stop -> stage -> fix -> land --prep -> re-ready` cycle (and re-approval if already approved). | .trackers/z-nile/issues/active/c0772/c0772.md:64 | .trackers/z-nile/issues/active/c0772/check.sh:40 | z-nile/go/internal/cmd/checkdesign/checkdesign.go:674 |
| c0772:S1: Add a pure static check in `z-nile/go/internal/cmd/checkdesign` that inspects `check.sh` (already loaded during `./zn check-design` and `./zn status <id> prepared`) and refuses when a `grep` checks `^--- PASS: ${<var>#^}` (without stripping a trailing `$`) in a `check.sh` whose `check` invocations pass a `$`-anchored Go test pattern (`^Test...$`), explaining the duration suffix and how to strip `${var%\$}` before matching `( /$)`. | .trackers/z-nile/issues/active/c0772/c0772.md:41 | .trackers/z-nile/issues/active/c0772/check.sh:38 | z-nile/go/internal/cmd/checkdesign/checkdesign.go:596 |
| c0772:AC1: `check-design` rejects unstripped `^--- PASS: ${var#^}` when `check.sh` passes a `$`-anchored `^Test...$` pattern | .trackers/z-nile/issues/active/c0772/c0772.md:60 | .trackers/z-nile/issues/active/c0772/check.sh:38 | z-nile/go/internal/cmd/checkdesign/checkdesign.go:621 |
| c0772:AC2: `check-design` accepts prefix-only patterns, trailing-`$` strips, and commented-out grep lines | .trackers/z-nile/issues/active/c0772/c0772.md:56 | .trackers/z-nile/issues/active/c0772/check.sh:39 | z-nile/go/internal/cmd/checkdesign/checkdesign.go:552 |
| c0772:AC3: `status prepared` refuses an unstripped pass-line anchor and accepts a fixed `check.sh` | .trackers/z-nile/issues/active/c0772/c0772.md:64 | .trackers/z-nile/issues/active/c0772/check.sh:40 | z-nile/go/internal/cmd/checkdesign/checkdesign.go:674 |
| c0772:AC4: Go formatting, vet, sigguard, and modtest/checkdesign package tests pass | .trackers/z-nile/issues/active/c0772/c0772.md:363 | .trackers/z-nile/issues/active/c0772/check.sh:41 | z-nile/go/internal/cmd/checkdesign/checkdesign_test.go:114 |
| c0772:AC5: none | .trackers/z-nile/issues/active/c0772/c0772.md:379 | .trackers/z-nile/issues/active/c0772/check.sh:38 | z-nile/go/internal/cmd/checkdesign/checkdesign.go:674 |
| c0772:AC6: none | .trackers/z-nile/issues/active/c0772/c0772.md:382 | .trackers/z-nile/issues/active/c0772/check.sh:38 | z-nile/go/internal/cmd/checkdesign/checkdesign.go:674 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/checkdesign/checkdesign.go | c0772:P1, c0772:P2, c0772:S1, c0772:AC1, c0772:AC2, c0772:AC3 |
| z-nile/go/internal/cmd/checkdesign/checkdesign_test.go | c0772:AC1, c0772:AC2, c0772:AC4 |
