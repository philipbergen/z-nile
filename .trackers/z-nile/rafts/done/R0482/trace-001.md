# Trace: R0482

Commit: f2b5f9b0c784416456e3602c46791dab062add6c

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0774:P1: `z-nile/go/internal/cmd/query/acceptance_test.go` (added in `c0570`, `R0452`) defines unexported package-scoped test helpers `runGit` (line 19) and `writeFile` (line 33) in `package query`. | .trackers/z-nile/issues/active/d0774/d0774.md:41 | .trackers/z-nile/issues/active/d0774/check.sh:38 | z-nile/go/internal/cmd/query/acceptance_test.go:19, z-nile/go/internal/cmd/query/acceptance_test.go:33 |
| d0774:P2: Promoted acceptance spec `z-nile/tests/acceptance/c0546/cli-and-basic-cmds.spec.luau` injects `c0546_basic_acceptance_test.go` into `z-nile/go/internal/cmd/query/` with its own package-scoped `runGit` (line 207) and `writeFile` (line 224) helpers, causing `go test ./internal/cmd/query` to fail compilation (`runGit redeclared in this block`, `writeFile redeclared in this block`) whenever `ZN_LUAU_SPECS=run` runs `c0546/cli-and-basic-cmds.spec.luau` (blocking `R0448` / `c0734`). | .trackers/z-nile/issues/active/d0774/d0774.md:42 | .trackers/z-nile/issues/active/d0774/check.sh:38 | z-nile/go/internal/cmd/query/acceptance_test.go:19, z-nile/go/internal/cmd/query/acceptance_test.go:33 |
| d0774:S1: Rename the unexported test helpers `runGit` and `writeFile` in `z-nile/go/internal/cmd/query/acceptance_test.go` (and all call sites within that file) to file-specific names (e.g. `accRunGit`, `accWriteFile`) so package `query` compiles cleanly alongside `c0546/cli-and-basic-cmds.spec.luau`. | .trackers/z-nile/issues/active/d0774/d0774.md:41 | .trackers/z-nile/issues/active/d0774/check.sh:38 | z-nile/go/internal/cmd/query/acceptance_test.go:19, z-nile/go/internal/cmd/query/acceptance_test.go:33 |
| d0774:AC1: `internal/cmd/query` compiles and passes `c0546` `TestC0546BasicQueryCommands` with no helper name collisions | .trackers/z-nile/issues/active/d0774/d0774.md:42 | .trackers/z-nile/issues/active/d0774/check.sh:38 (runs `acceptance/d0774_test.go` `TestD0774AC1_QueryCompilesWithC0546BasicAcceptance`) | z-nile/go/internal/cmd/query/acceptance_test.go:19, z-nile/go/internal/cmd/query/acceptance_test.go:33 |
| d0774:AC2: Go formatting, vet, sigguard, and `modtest`/`query` package tests pass | .trackers/z-nile/issues/active/d0774/d0774.md:42 | .trackers/z-nile/issues/active/d0774/check.sh:39 | z-nile/go/internal/cmd/query/acceptance_test.go:19, z-nile/go/internal/cmd/query/acceptance_test.go:33 |
| d0774:AC3: none | .trackers/z-nile/issues/active/d0774/d0774.md:125 (vacuous: no Judged criteria; the tool derives a claim from `none`) | .trackers/z-nile/issues/active/d0774/check.sh:38 (vacuous: no Judged criteria) | z-nile/go/internal/cmd/query/acceptance_test.go:19 (vacuous: no Judged criteria) |
| d0774:AC4: none | .trackers/z-nile/issues/active/d0774/d0774.md:128 (vacuous: no Observed criteria; the tool derives a claim from `none`) | .trackers/z-nile/issues/active/d0774/check.sh:38 (vacuous: no Observed criteria) | z-nile/go/internal/cmd/query/acceptance_test.go:19 (vacuous: no Observed criteria) |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/query/acceptance_test.go | d0774:P1, d0774:P2, d0774:S1, d0774:AC1, d0774:AC2 |
