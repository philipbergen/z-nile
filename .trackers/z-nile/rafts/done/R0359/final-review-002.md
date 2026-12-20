# Review 002: R0359 (final mode)
Inputs: commit `46cdb795ea7f52b0732b94f31bd8141f404b7683` (`HEAD` `624bb1158d` with round-2 trace skeleton filled), `git diff 4f10a3cad7..46cdb795ea`, `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0359/{final-review-001.md,final-refute-001.md,trace.md}`, `go test -v -count=1 ./internal/tmp ./internal/cmd/tmp` (PASS, 9/9, 0.045s), `./zn check c0194` (PASS), `z-nile/check.sh --affected` (GATE PASSED, 434.9s), `./zn trace R0359 --check` (`ok: R0359`).

## Round 1 resolution
- **F1** (closed): `PrepareCaches` (`z-nile/go/internal/tmp/jail.go:62-75`) now calls `HomesOf(sub)` for every direct `.git` checkout child and checks `os.Lstat(home)` is a plain non-symlink directory before ensuring `home/.cache`, while retaining the `.tracker` checks for standalone/stand-in fixtures. `TestPrepareCachesProjectsTomlAndSymlink` (`z-nile/go/internal/tmp/tmp_test.go:175-217`) verifies `projects.toml` discovery (`.trackers/z-nile`, `.trackers/pickman`), skips unrelated `docs/`, and skips a symlinked home without writing through it.
- **F2** (closed): `resolveGitCommonDir` (`z-nile/go/internal/tmp/jail.go:108-146`) resolves both normal `.git` directories and worktree `.git` files (`gitdir:` + `commondir`). `BuildJailPlan` (`z-nile/go/internal/tmp/jail.go:190-209`) appends `inh.Common` or `resolveGitCommonDir(outerCheckout)` (falling back to `outerCheckout/.git` only when `outerCheckout` has no `.git`) to `PICKMAN_FENCE_REAL_GIT` and never exports `GIT_COMMON_DIR`; `z-nile/go/internal/cmd/tmp/tmp.go:307-310` no longer copies `GIT_COMMON_DIR` into `inh.Common`. `TestBuildJailPlanWorktreeCommonDirAndNoExport` (`z-nile/go/internal/tmp/tmp_test.go:219-269`) covers worktree resolution, explicit `inh.Common`, and the absence of `GIT_COMMON_DIR` in `plan.Env`.
- **F3** (closed): `_pickman_tmp_root_of` (`z-nile/lib/tmp.sh:11-53`) strips trailing slashes, splits `*/.cache/.tmp` and `*/.cache/.tmp/*` into `.cache`, `.tmp`, and suffix components, and runs `_pickman_tmp_refuse_link` on every component before returning or falling back, failing closed on symlinks or non-directory files. `z-nile/tests/lib/cachepaths.luau:428-429` records the two new `.cache` pattern lines in `ALLOWED`, and `TestTmpShSymlinkGuards` (`z-nile/go/internal/tmp/tmp_test.go:271-340`, with `// affected: local`) proves all three symlink cases fail closed and write nothing to symlink targets or the current checkout.

## Code checks summary (round 2)
- **Correctness / Weak tests**: All three round-1 fixes are real, minimal, well-tested, and introduce no regressions; `go test -v -count=1 ./internal/tmp ./internal/cmd/tmp` (9/9), `./zn check c0194`, `z-nile/check.sh --affected` (434.9s), and `./zn trace R0359 --check` all pass.
- **Sequestration**: Pass (`git diff --find-renames=100% --name-status origin/main...HEAD` over sequestered paths lists only `A .trackers/z-nile/issues/active/c0194/acceptance/watch.txt` and the two declared `c0075` override specs).
- **Design adherence / Architecture / Performance / Repository safety / Bounded commands / Overrides / Ruling lines / Avoid list / Taste / Mutants / Lessons**: No new issues in the round-2 diff.

## Judged criteria (final mode)
None (`c0194.md` declares no Judged criteria).

Verdict: approve
