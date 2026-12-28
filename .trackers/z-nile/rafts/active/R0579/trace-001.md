# Trace: R0579

Commit: 17519dbede5fc2ee1074d9f84d5c5ad9ce8b5f0b

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0838:P1: Fold cmd/goaffected into zn affected --go instead of running go run ./cmd/goaffected on every gate |  |  |  |
| c0838:AC1: `zn affected --go` matches `cmd/goaffected` selection, flags, `--base` git-diff, and error exit codes |  |  |  |
| c0838:AC2: `z-nile/check.sh` invokes `./zn affected --go`, preserves allowlisted temp/pipe patterns, and falls back cleanly |  |  |  |
| c0838:AC3: Overridden promoted specs (`f0615/ac2`, `d0724`, `d0785`), unchanged `cmd/goaffected` specs, and `z-nile/go` hygiene pass |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/internal/cmd/affected/affected.go |  |
| z-nile/go/internal/cmd/affected/affected_test.go |  |
| z-nile/tests/acceptance/d0724/d0724_test.go |  |
| z-nile/tests/acceptance/d0785/d0785_test.go |  |
| z-nile/tests/acceptance/f0615/ac2_gate_test.go |  |
