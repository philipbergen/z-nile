# Lesson harvest: c0610

- design-review-001 F1 (erred zz-test, upstream z-design): zz-test/dry-run-promoted-specs-under-the-guard-scan
- design-review-001 F2 (erred z-design): one-off: R9 merge-commit and reflog heuristics needed second-parent-only ancestry and branch-authored reflog checks to avoid pruning fresh or synced workflow worktrees
- design-review-001 F3 (erred z-design): one-off: --all-merged needed boolean-flag registration in both main.luau and cli/flags.go so trailing arguments are rejected rather than swallowed
- design-review-001 F4 (erred z-design): one-off: R6 TMPDIR sweeper needed cross-sandbox same-UID EPERM/sysctl liveness, atomic .zn-owner creation, and check.sh/startId acceptance coverage
- design-review-001 F5 (erred z-design): one-off: check.sh cache sweep needed non-blocking tests-run.lock, and R4 needed mid-run fixture-templates preservation and per-file ZN_FIXTURE_MANIFEST rotation
- design-review-001 F6 (erred z-design): one-off: pickman_fence needed to forward jail arg to pickman_fence_sentinel before PICKMAN_TEST_JAIL export, preserve quiet return 1 for pickman_home_fence, and stamp <phys>/tmp in fence.luau
- design-review-001 F7 (erred z-design): one-off: z-nile/check.sh needed top-of-script ZN_SCRATCH_DIR validation before bounded.pl, physical resolution of roots, and shared GOCACHE in check.sh and Go acceptance specs
- design-review-001 F8 (erred none): one-off: low polish expanding sudo/tmutil static scan to all 14 touched code files and noting worktree-prune [--all-merged] in zz-rules line 59
- design-review-002 F1 (erred zz-review): zz-review/run-the-evidence-you-cite
- design-review-002 F2 (erred z-design): one-off: R12 --plan edit broke c0545/concurrency.spec.luau pinned bounded.pl block, unguarded scratch.sh sourcing broke partial-copy gate/gobuild specs, and landed c0609/R0302 pins go_shared_cache
- design-review-002 F3 (erred zz-test, upstream z-design): one-off: worktree-prune-all-merged.spec.luau duplicated full engine.copy across 4 repos and 56 worktrees instead of keeping engine files gitignored outside worktrees
- design-review-003 F1 (erred zz-test, upstream z-design): one-off: capture-landed commits advanced origin/main without backdating so old-scratch and old-detached inherited now headCommitterTime, and plain git status --porcelain rewrote worktree index mtime across multi-step runs
- design-review-003 F2 (erred z-design): one-off: invoking <root>/zn from inside a worktree cd's to ZN_TOP, so worktree-prune must resolve here from callerDir via gitroot.hereDir()/cli.HereDir instead of repoRoot
