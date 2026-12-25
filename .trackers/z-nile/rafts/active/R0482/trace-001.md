# Trace: R0482

Commit: f2b5f9b0c784416456e3602c46791dab062add6c

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0774:P1: `z-nile/go/internal/cmd/query/acceptance_test.go` (added in `c0570`, `R0452`) defines unexported package-scoped test helpers `runGit` (line 19) and `writeFile` (line 33) in `package query`. |  |  |  |
| d0774:P2: Promoted acceptance spec `z-nile/tests/acceptance/c0546/cli-and-basic-cmds.spec.luau` injects `c0546_basic_acceptance_test.go` into `z-nile/go/internal/cmd/query/` with its own package-scoped `runGit` (line 207) and `writeFile` (line 224) helpers, causing `go test ./internal/cmd/query` to fail compilation (`runGit redeclared in this block`, `writeFile redeclared in this block`) whenever `ZN_LUAU_SPECS=run` runs `c0546/cli-and-basic-cmds.spec.luau` (blocking `R0448` / `c0734`). |  |  |  |
| d0774:S1: Rename the unexported test helpers `runGit` and `writeFile` in `z-nile/go/internal/cmd/query/acceptance_test.go` (and all call sites within that file) to file-specific names (e.g. `accRunGit`, `accWriteFile`) so package `query` compiles cleanly alongside `c0546/cli-and-basic-cmds.spec.luau`. |  |  |  |
| d0774:AC1: `internal/cmd/query` compiles and passes `c0546` `TestC0546BasicQueryCommands` with no helper name collisions |  |  |  |
| d0774:AC2: Go formatting, vet, sigguard, and `modtest`/`query` package tests pass |  |  |  |
| d0774:AC3: none |  |  |  |
| d0774:AC4: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/query/acceptance_test.go |  |
