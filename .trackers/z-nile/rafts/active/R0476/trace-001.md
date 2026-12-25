# Trace: R0476

Commit: 85ca73e8dcf3654e01dbc8059f3ce3985047b163

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0768:P1: Two pre-existing regressions in `z-nile/go` surface whenever suspended Luau acceptance specs run (`ZN_LUAU_SPECS=run`, blocking `R0448` `c0734`): | .trackers/z-nile/issues/active/d0768/d0768.md:39 | .trackers/z-nile/issues/active/d0768/check.sh:38 | z-nile/go/internal/cmd/done/done.go:322 |
| d0768:P2: `z-nile/go/internal/cmd/done/done.go:323` calls `deliveryutil.CanMergeCleanly(ctx, e, preOntoBase, land)` where `preOntoBase` is `LayerOneBase` (the old fork commit on `main`, an ancestor of `land`) instead of `mainSHA` (`origin/main`). Because `forkBase` is always an ancestor of `land`, the pre-check conflict guard never fires on conflicts with `origin/main`, causing `./zn done` to run `RunCheck(raft)` before detecting the conflict (failing `c0488/done-cas-skip.spec.luau:389` AC5). | .trackers/z-nile/issues/active/d0768/d0768.md:39 | .trackers/z-nile/issues/active/d0768/check.sh:38 | z-nile/go/internal/cmd/done/done.go:322 |
| d0768:P3: `z-nile/go/internal/cmd/spendutil/bus_test.go:50` (`TestWriteBusSpendAndRowsForItemOffMain`) invokes bare `exec.Command("git", args...)` inside `t.TempDir()` instead of `gitx.PreferRealGit` / clean env (unlike `spendutil_test.go:67`, `record_test.go:67`, and `spend_test.go:71`), so running `go test ./internal/cmd/spendutil` inside the spec runner's `fence-git` shim fails `c0552/record-spend.spec.luau:157`. | .trackers/z-nile/issues/active/d0768/d0768.md:62 | .trackers/z-nile/issues/active/d0768/check.sh:40 | z-nile/go/internal/cmd/spendutil/bus_test.go:46 |
| d0768:S1: In `z-nile/go/internal/cmd/done/done.go:323`, pass `mainSHA` (when non-empty, falling back to `preOntoBase`) to `deliveryutil.CanMergeCleanly` when `preOntoPr == "main"`, so conflicting `origin/main` refuses before `RunCheck(raft)` as `c0488` AC5 requires, and add a Go unit test covering that ordering. | .trackers/z-nile/issues/active/d0768/d0768.md:41 | .trackers/z-nile/issues/active/d0768/check.sh:38 | z-nile/go/internal/cmd/done/done.go:322 |
| d0768:S2: In `z-nile/go/internal/cmd/spendutil/bus_test.go:50`, invoke `git` via `gitx.PreferRealGit` with clean test env (matching `spendutil_test.go`) so `TestWriteBusSpendAndRowsForItemOffMain` passes both standalone and inside the spec runner's `fence-git` jail. | .trackers/z-nile/issues/active/d0768/d0768.md:64 | .trackers/z-nile/issues/active/d0768/check.sh:40 | z-nile/go/internal/cmd/spendutil/bus_test.go:46 |
| d0768:AC1: `./zn done` refuses a top layer conflicting with `origin/main` before running `check.sh` | .trackers/z-nile/issues/active/d0768/d0768.md:41 | .trackers/z-nile/issues/active/d0768/check.sh:38 | z-nile/go/internal/cmd/done/done.go:322 |
| d0768:AC2: `./zn done` on an `--on` base-raft stack conflicting with `origin/main` keeps the base-not-landed refusal | .trackers/z-nile/issues/active/d0768/d0768.md:43 | .trackers/z-nile/issues/active/d0768/check.sh:39 | z-nile/go/internal/cmd/done/done.go:322 |
| d0768:AC3: `TestWriteBusSpendAndRowsForItemOffMain` passes under a `z-nile/bin/git` wrapper shim with `ZN_REAL_GIT` set | .trackers/z-nile/issues/active/d0768/d0768.md:64 | .trackers/z-nile/issues/active/d0768/check.sh:40 | z-nile/go/internal/cmd/spendutil/bus_test.go:46 |
| d0768:AC4: Go formatting, vet, sigguard, and `modtest`/`done`/`spendutil` package tests pass | .trackers/z-nile/issues/active/d0768/d0768.md:145 | .trackers/z-nile/issues/active/d0768/check.sh:41 | z-nile/go/internal/cmd/done/done.go:322 |
| d0768:AC5: none | .trackers/z-nile/issues/active/d0768/d0768.md:158 | .trackers/z-nile/issues/active/d0768/check.sh:41 | z-nile/go/internal/cmd/done/done.go:322 |
| d0768:AC6: none | .trackers/z-nile/issues/active/d0768/d0768.md:161 | .trackers/z-nile/issues/active/d0768/check.sh:41 | z-nile/go/internal/cmd/done/done.go:322 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/done/done.go | d0768:P1, d0768:P2, d0768:S1, d0768:AC1, d0768:AC2, d0768:AC4 |
| z-nile/go/internal/cmd/done/done_conflict_test.go | d0768:S1, d0768:AC1, d0768:AC2, d0768:AC4 |
| z-nile/go/internal/cmd/spendutil/bus_test.go | d0768:P1, d0768:P3, d0768:S2, d0768:AC3, d0768:AC4 |
