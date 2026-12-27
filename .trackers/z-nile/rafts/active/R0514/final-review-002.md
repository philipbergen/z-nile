# Review 002: R0514 (final mode)
Inputs: 64308b319aaf6382a18d42e85193c3a113bf0ea7 (top layer a481f4bf33fbac130f42b06ddf44c619b521049f; trace-002 verified ok), final-review-001.md, final-refute-001.md, harvest.md, git diff e8de256e391f2fe6d1c92a9f7b25a04a683e5c53..HEAD, git diff origin/main...HEAD -- .trackers/z-nile/issues/active/f0750/acceptance/

Acceptance audit: f0750 pass — acceptance/tributary_describe_test.go adds only a bounded 15s post-assertion waitForDetachQuiet teardown helper at the end of TestF0750AC4 and TestF0750AC5 to prevent a t.TempDir() RemoveAll race with detached refresh cleanup, covered by build guess G3 with all AC invariants, check.sh, and Overrides: none intact.

## Round 2 delta verification (against final-review-001.md and final-refute-001.md)
- **F1 [high]** (`--tributary <name>` without `--project` in multi-project repos): **accepted / closed**. `collectProject` (`z-nile/go/internal/cmd/tributarydesc/collect.go:23,60-65`) now takes `scoped` from `RunWithOptions` (`tributarydesc.go:203`), returning `nil, true, nil` when `!scoped` so other projects are scanned while single-project scoped runs retain the `<root>/tributaries.toml` error and global misses fail closed at `tributarydesc.go:214-216`. Verified by `TestUnscopedTributaryAcrossMultipleProjects` (`tributarydesc_test.go:216-240`).
- **F2 [medium]** (empty `tributaries.toml` silently exiting 0 when `--project` targeted): **accepted / closed**. `collectProject` (`collect.go:43-48`) now checks `len(defined) == 0` after `query.CheckTributaries(defined)`, failing closed with `%s defines no tributaries` when `explicit` is true and skipping silently otherwise. Verified by `TestEmptyTributariesTOMLFailsWhenExplicitlyScoped` (`tributarydesc_test.go:242-259`).
- **F3 [medium]** (`zn done` triggering detached refresh against the ephemeral raft worktree): **accepted / closed**. `afterLanding` (`z-nile/go/internal/cmd/done/done.go:1470-1502`) keeps `refreshEnv := e`, updates `refreshEnv.RepoRoot = root` when `!moved` and `deliveryutil.PullMain` succeeds with empty `words`, and passes `refreshEnv` to `tributarydesc.TargetsForRaft` and `tributarydesc.TriggerAsync`, keeping `land.go` and `rebalance.go` unchanged. (No new linked-worktree unit test was added in `done`, which is acceptable given the 4-line assignment and end-to-end coverage in `TestF0750AC5`.)
- **F4 [low]** (dead no-op loop in `targetFromDoc`): **accepted / closed**. Dead `frontmatter.IDList` loop removed from `z-nile/go/internal/cmd/tributarydesc/refresh.go:172`.
- **New defects in touched lines**: none.

## Code and design checks (Round 2)
- **Correctness**: Ran `z-nile/check.sh --affected` (`stylua`, `selene`, `skills --check`, `doctor --parity`, `gofmt`, `go vet`, `go build`, and all affected Go packages including `cmd/zn`, `internal/cmd/done`, `internal/cmd/gostatus`, `internal/cmd/land`, `internal/cmd/rebalance`, `internal/cmd/stateutil`, `internal/cmd/tributarydesc`, `internal/tributarydesc`, `internal/modtest`, `internal/znguards/repoguards` passed; an unrelated parallel-load flake in `znile/cmd/znlive` `TestWriteRightAfterShutdown` passed on immediate re-run `go test -count=1 ./cmd/znlive` in 8.184s). Ran `ZN_PROOF_CACHE=off ./zn check f0750` (6/6 criteria passed).
- **Trace**: Filled `trace.md` against `a481f4bf33fbac130f42b06ddf44c619b521049f` and verified `./zn trace R0514 --check` (`ok: R0514`).
- **Sequestration**: Re-checked `git diff --find-renames=100% --name-status origin/main...HEAD` on `check.sh` and `acceptance/**`: unchanged from Round 1 (`M acceptance/tributary_describe_test.go` audited `pass` above; `A acceptance/watch.txt` from `./zn finish`; `check.sh` untouched).
- **Harvest & lessons**: `harvest.md` records all four Round 1 findings (`F1`–`F4`) with matching `erred`/`upstream` attribution.
- **Repository safety / Bounded commands / Overrides / Mutants / Avoid / Taste**: Unchanged from Round 1; all touched lines stay within `.cache/` fixtures and existing pure/adapter boundaries, `Overrides: none`, `[gate] mutants = "suspended"`.

## Judged criteria (final mode)
- none (f0750 declares no Judged criteria)

Verdict: approve
