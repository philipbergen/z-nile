# Trace: R0579

Commit: 17519dbede5fc2ee1074d9f84d5c5ad9ce8b5f0b

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0838:P1: Fold cmd/goaffected into zn affected --go instead of running go run ./cmd/goaffected on every gate | .trackers/z-nile/issues/active/c0838/c0838.md:45 | .trackers/z-nile/issues/active/c0838/check.sh:45; .trackers/z-nile/issues/active/c0838/check.sh:46 | z-nile/go/internal/cmd/affected/affected.go:45; z-nile/check.sh:383 |
| c0838:AC1: `zn affected --go` matches `cmd/goaffected` selection, flags, `--base` git-diff, and error exit codes | .trackers/z-nile/issues/active/c0838/c0838.md:48 | .trackers/z-nile/issues/active/c0838/check.sh:45 | z-nile/go/internal/cmd/affected/affected.go:29; z-nile/go/cmd/zn/main.go:220 |
| c0838:AC2: `z-nile/check.sh` invokes `./zn affected --go`, preserves allowlisted temp/pipe patterns, and falls back cleanly | .trackers/z-nile/issues/active/c0838/c0838.md:72 | .trackers/z-nile/issues/active/c0838/check.sh:46 | z-nile/check.sh:383 |
| c0838:AC3: Overridden promoted specs (`f0615/ac2`, `d0724`, `d0785`), unchanged `cmd/goaffected` specs, and `z-nile/go` hygiene pass | .trackers/z-nile/issues/active/c0838/c0838.md:100 | .trackers/z-nile/issues/active/c0838/check.sh:47 | z-nile/tests/acceptance/f0615/ac2_gate_test.go:33; z-nile/tests/acceptance/d0724/d0724_test.go:213; z-nile/tests/acceptance/d0785/d0785_test.go:188 |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh | c0838:P1, c0838:AC2 |
| z-nile/go/cmd/zn/main.go | c0838:P1, c0838:AC1 |
| z-nile/go/internal/cmd/affected/affected.go | c0838:P1, c0838:AC1 |
| z-nile/go/internal/cmd/affected/affected_test.go | c0838:AC1, c0838:AC3 |
| z-nile/tests/acceptance/d0724/d0724_test.go | c0838:AC3 |
| z-nile/tests/acceptance/d0785/d0785_test.go | c0838:AC3 |
| z-nile/tests/acceptance/f0615/ac2_gate_test.go | c0838:AC3 |
