# Review 002: R0502 (final mode)
Inputs: b9d6a01237ea4cae9d32dde971f9d9ac120412ea (finish commit afcf27f59ba40427c69ec2216ba410a8ad430eaa, delta `git diff 4ede095c74..HEAD` and `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0502/{R0502.md,final-review-001.md,final-refute-001.md,harvest.md,trace-001.md}`, `z-nile/go/internal/cmd/audit/{source.go,split.go,split_test.go}`)

## Round 1 resolution
- `final-review-001 F1`: **fixed** in `afcf27f59b`. `audit.OpenTree` (`z-nile/go/internal/cmd/audit/source.go:329-346`) now loads `guesses.md` for issue items (preserving `TreeCache` OID deduplication) and wires a git-only `PreSplitDoc` callback via `preSplitDocFromGitAt`; `auditMovedGuesses` (`z-nile/go/internal/cmd/audit/split.go:254-257`) fails closed with an `error` `moved-guess` finding (`unreadable guesses.md`) when `t.IsFile(rel)` is true and `t.ReadFile(rel)` returns `!ok`; `z-nile/go/internal/cmd/audit/split_test.go` exercises `OpenTree.RunAudit()` on both commit SHAs and raw tree SHAs (`HEAD^{tree}`). Two defects introduced by the Round 1 -> Round 2 changes remain below.

### F1 [high] Post-finish commit `b9d6a01237` touches `.trackers/z-nile/rafts/active/R0502/harvest.md`, breaking `./zn trace R0502`, `./zn trace R0502 --check`, and `./zn done R0502`
Where: commit `b9d6a01237ea4cae9d32dde971f9d9ac120412ea` (`.trackers/z-nile/rafts/active/R0502/harvest.md`), checked by `z-nile/go/internal/cmd/guardutil/layergit.go:465` (`IsPostFinishPath`) and `z-nile/go/internal/cmd/trace/trace.go:462,586` (`isTrackerFileOf`, `StaleReasonFor`)
Evidence:
After squashing the Round 1 fix with `./zn finish f0450` into `afcf27f59ba40427c69ec2216ba410a8ad430eaa`, commit `b9d6a01237ea` (`R0502: final-refute-001, harvest, and trace-001`) added `.trackers/z-nile/rafts/active/R0502/harvest.md` on top of the finish commit. Neither `guardutil.IsPostFinishPath` nor `trace.isTrackerFileOf` allows `<raftDir>/harvest.md` in a post-finish commit (only `<issueDir>/harvest.md` is permitted post-finish). Observed commands at `HEAD`:
1. `./zn trace R0502` exits 1: `f0450 is not finished: zn finish f0450`.
2. `./zn trace R0502 --check --file /Users/philipbergen/code/pickman/.cache/dispatch/R0502/zz-review-final-R0502-2/trace.md` exits 1: `row Commit, commit: table is stale (commit b9d6a01237ea on R0502/1/f0450 touches non-tracker file .trackers/z-nile/rafts/active/R0502/harvest.md after finish)`.
3. `./zn done R0502` invokes `trace.Run(..., "--check")` (`z-nile/go/internal/cmd/done/done.go:649-661`), so the raft cannot land.
Critique:
Per `zz-review` Final mode step 2, any `./zn trace <R-id> --check` failure or post-finish stale commit is a high finding, and this blocks landing completely. The author will be tempted to either (a) widen `guardutil.IsPostFinishPath` / `trace.isTrackerFileOf` in `f0450` (out of scope for `f0450`), or (b) run `./zn finish f0450` first and then commit `final-refute-002.md` and an updated `.trackers/z-nile/rafts/active/R0502/harvest.md` in a new post-finish commit, which immediately reproduces the exact same failure on Round 3.
Consequences:
If the author writes `final-refute-002.md`, updates `.trackers/z-nile/rafts/active/R0502/harvest.md` (with the `final-review-002` entries alongside `final-review-001`), and applies F2 before running `./zn finish f0450`, `./zn finish f0450` folds all of them into the single finish commit `f0450: Close work already on main` with zero post-finish commits on `R0502/1/f0450`. Then `./zn trace R0502` exits 0 with the new finish SHA, and Round 3's dispatcher-filed `final-review-003.md` and `trace-003.md` are both permitted by `IsPostFinishPath` and `isTrackerFileOf`, allowing `./zn trace R0502 --check` and `./zn done R0502` to pass cleanly. Do not edit `trace-001.md` manually (the reviewer/dispatcher writes `trace-NNN.md`, and `b9d6a01237`'s manual edit left stale `split.go` line numbers after `preSplitDocFromGitAt` shifted lines by +47).
Recommendation:
Write `final-refute-002.md` and update `.trackers/z-nile/rafts/active/R0502/harvest.md` (along with the F2 fix) on `R0502/1/f0450` **before** running `./zn finish f0450`, so `.trackers/z-nile/rafts/active/R0502/harvest.md` is folded into the finish commit and no commit after the finish commit touches `harvest.md`. Verify `./zn trace R0502` exits 0 before ending the revision. Do not modify `guardutil.IsPostFinishPath` or `trace.isTrackerFileOf` in `f0450`.
Erred: zz-execute
Upstream: none

### F2 [medium] `preSplitDocFromGitAt` passes non-`top` pathspecs to `git log`, failing open to `split-no-baseline` when `OpenTree` is called from a subdirectory
Where: `z-nile/go/internal/cmd/audit/split.go:20-41` (`preSplitDocFromGitAt`), wired from `z-nile/go/internal/cmd/audit/source.go:330-332` (`OpenTree`)
Evidence:
`audit.OpenTree` explicitly supports being called with `dir` set to a subdirectory of a git repository (`TestOpenTreeSymlinkAndSubdirAndCache` in `z-nile/go/internal/cmd/audit/audit_test.go:315` calls `OpenTree(ctx, filepath.Join(dir, "z-nile"), env, head, cache)`): `lsTree` passes `--full-tree`, and `gitx.BatchReadEnv` / `git show <sha>:<p>` use repo-root-relative `<rev>:<path>` specs. However, the newly added `preSplitDocFromGitAt` (`split.go:40`) runs `git log --first-parent --format=%H <logRef> -- <paths...>` with unprefixed `.trackers/...` pathspecs, which git resolves relative to `cwd` (`root`). Verified directly in this checkout:
- `git -C z-nile log --first-parent --format=%H -n 1 HEAD -- .trackers/z-nile/issues/active/f0450/f0450.md` outputs `0` lines.
- `git -C z-nile log --first-parent --format=%H -n 1 HEAD -- ":(top).trackers/z-nile/issues/active/f0450/f0450.md"` outputs `1` line.
When `OpenTree` is invoked from a subdirectory on a repo with a split issue, `preSplitDocFromGitAt` returns `("", false)` and `auditSplits` (`split.go:207-215`) emits only a non-blocking `warning` (`split-no-baseline`), failing open.
Critique:
The newly added helper breaks `OpenTree`'s subdirectory contract and re-opens a fail-open path in `auditSplits`. The author will be tempted to prefix `paths` in place with `:(top)` and accidentally pass `:(top)` to `git show sha+":"+p` as well, which would break `git show`.
Consequences:
Building a separate `logPaths` slice with `":(top)" + p` for the `git log` arguments while keeping plain repo-root-relative `paths` for `git show sha+":"+p` fixes subdirectory invocations identically to repo-root invocations with zero extra git subprocesses.
Recommendation:
In `z-nile/go/internal/cmd/audit/split.go` (`preSplitDocFromGitAt`), pass `":(top)" + p` pathspecs to `git log` (keeping unprefixed `paths` for `git show sha+":"+p`), and add a subtest in `TestOpenTreeAuditsSplitsAndMovedGuesses` (`z-nile/go/internal/cmd/audit/split_test.go`) invoking `OpenTree(ctx, filepath.Join(dir, "z-nile"), ...)` on `badSHA` and `badTree` asserting that the `error` `split` finding (`Beta runs.`) is reported from a subdirectory.
Erred: zz-execute
Upstream: none

## Code mode checks (Round 2 delta)
- **Correctness**: `./zn check R0502` passed 3/3 (`RC0: project gate passes (affected)`, `RC0: f0450 acceptance checks pass`, `RC0: acceptance specs will survive promotion into tests/`); `go test -v ./internal/cmd/audit/...`, `go vet ./internal/cmd/audit/...`, and `gofmt -l internal/cmd/audit/` all pass cleanly. `./zn trace R0502` and `./zn trace R0502 --check --file .../trace.md` both fail on post-finish commit `b9d6a01237` (F1); `preSplitDocFromGitAt` fails open from a subdirectory (F2).
- **Sequestration**: Re-checked `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'`: lists only `A .trackers/z-nile/issues/active/f0450/acceptance/watch.txt` (updated by `./zn finish f0450` to add `z-nile/go/internal/cmd/audit/source.go`, explicitly exempt). Zero `check.sh` or `acceptance/*.go` files were modified, so no `Acceptance audit:` lines are required.
- **Weak tests**: New unit tests in `z-nile/go/internal/cmd/audit/split_test.go` cover `OpenTree` on both commit SHAs and raw tree SHAs for broken splits, duplicate unquoted sentences, missing/unparseable moved guesses, unreadable `guesses.md`, and valid splits; needs the subdirectory `OpenTree` subtest per F2.
- **Design adherence / Architecture rules / Performance / Repository safety / Lessons / Ruling line / Bounded commands / Overrides / Mutants / Comprehension goldfish / Evidence verification / Code simplification / Avoid list / Taste**: Verified over the Round 1 -> Round 2 delta (`source.go`, `split.go`, `split_test.go`, `final-refute-001.md`, `harvest.md`): `TreeCache` OID deduplication is preserved, no working-tree reads occur in `OpenTree`, no real-repo mutations or guard weakenings exist in `split_test.go`, `harvest.md` matches `final-review-001.md` attributions (`lessons_harvest` and `mutants` are suspended in `origin/main:z-nile/settings.toml`), and no Avoid/Taste/Override violations were introduced. No `Level:` or `Approval:` raise applies.

## Judged criteria (final mode)
- none (`f0450.md` declares `### Judged: none`)

Verdict: changes
