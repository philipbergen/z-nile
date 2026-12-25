# Trace: R0483

Commit: 0d19123551ccb166bc7c1d57cf7cc8954447bcef

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0773:P1: Two regressions on `origin/main` break `ZN_LUAU_SPECS=run` promoted acceptance specs (blocking `R0448` / `c0734` and real `--on` stacked raft readies): |  |  |  |
| d0773:P2: **`query/acceptance_test.go` test-helper symbol collision (`c0570`):** `z-nile/go/internal/cmd/query/acceptance_test.go:19,33` defines package-scoped test helpers `runGit` and `writeFile`, which collide at compile time (`runGit redeclared in this block`, `writeFile redeclared in this block`) when `z-nile/tests/acceptance/c0546/cli-and-basic-cmds.spec.luau` injects `c0546_basic_acceptance_test.go` (lines 207, 224) into package `query`. |  |  |  |
| d0773:P3: **`ready --on <base-raft>` checkpaths lint ignores the `--on` base tree (`d0587`):** In `z-nile/go/internal/cmd/ready/ready.go:463-487` and `lintReadySnapshotAt` (`ready.go:651-666`), `ready` runs `deliveryutil.LintCheckSnapshot` against only `origin/main`'s file list (before and without adding paths from the `--on` base raft's tip commit). When readying a raft `R0020 --on R0010` whose member `check.sh` references a file created by the unlanded base raft `R0010` (such as `test -f src/base.luau` in `z-nile/tests/acceptance/d0331/on-landed.spec.luau:22`), `ready` falsely refuses with `non-home-relative or missing path: src/base.luau`, breaking all 4 cases of `d0331/on-landed.spec.luau`. |  |  |  |
| d0773:S1: Rename the unexported test helpers `runGit` and `writeFile` in `z-nile/go/internal/cmd/query/acceptance_test.go` (and their call sites in that file) to prefixed names (e.g. `accRunGit`, `accWriteFile`) so package `query` compiles cleanly alongside `c0546/cli-and-basic-cmds.spec.luau`. |  |  |  |
| d0773:S2: In `z-nile/go/internal/cmd/ready/ready.go`, when `--on <base-raft>` is given, resolve the base raft's tip commit and union its `ls-tree -r --name-only` paths into the path set passed to `deliveryutil.LintCheckSnapshot` (while still reading `check.sh` itself from `origin/main` and still refusing paths missing from both `origin/main` and the `--on` base tip), so `ready --on` accepts base-raft files and `d0331/on-landed.spec.luau` passes 4/4. |  |  |  |
| d0773:AC1: `./zn ready <R-id/issue-id> --on <base-raft>` accepts check.sh paths introduced by the unlanded base raft tip (and origin/main) while reading check.sh from origin/main |  |  |  |
| d0773:AC2: `./zn ready <R-id> --on <base-raft>` and plain `./zn ready <R-id>` still refuse missing paths without advancing origin/main |  |  |  |
| d0773:AC3: Go hygiene passes (gofmt, vet, sigguard, and ready package unit tests) |  |  |  |
| d0773:AC4: none |  |  |  |
| d0773:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/ready/ready.go |  |
| z-nile/go/internal/cmd/ready/ready_test.go |  |
