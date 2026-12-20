# Review 001: R0306 (final mode)
Inputs: commit e535feb5fe (top layer finish commit 2dae1b5a58, origin/main b8322b079c); git diff origin/main...HEAD (66 files, +3098/-33); R0306.md, f0530.md, f0531.md, f0504.md, f0627.md, their guesses.md, check.sh, and captures; trace.md (filled and verified with `./zn trace R0306 --check` -> `ok: R0306`); `./zn check R0306` (15/16 PASS; `RC0: project gate passes (affected)` hit a transient flake in `TestCollectHotParityWithCollect` which passed in 0.96s on direct re-run; all four member `check.sh`, `promote-check`, and RC1–RC6 passed).

### F1 [high] Sequestered acceptance files `f0530/acceptance/fixture_test.go` and `f0531/acceptance/fixture_test.go` were modified during execution
Where: `.trackers/z-nile/issues/active/f0530/acceptance/fixture_test.go:160-174`, `.trackers/z-nile/issues/active/f0531/acceptance/fixture_test.go:161-175,324-338` (commit `333598d7ae`)
Evidence: Running `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists `M .trackers/z-nile/issues/active/f0530/acceptance/fixture_test.go` and `M .trackers/z-nile/issues/active/f0531/acceptance/fixture_test.go` (in addition to the `A .../acceptance/watch.txt` files written by `./zn finish`). Commit `333598d7ae` (`f0530: Steelman and avoid briefs`) added 15 lines to `f0530`'s `fixture_test.go` and 30 lines to sibling ticket `f0531`'s `fixture_test.go` to bypass `/z-nile/bin` via `ZN_REAL_GIT` or `PATH` filtering when invoking `git`, and neither ticket's Verification log discloses modifying those acceptance files.
Critique: Modifying sequestered acceptance files during execution violates `zz-review` Code mode item 2 (Sequestration) and `zz-test` ("During execution they must not change... If one is actually wrong, the executor stops and escalates; it doesn't patch it"), and `f0530`'s layer also modified a sibling ticket's sequestered file. The author will be tempted to keep the patches as a dispatch-environment workaround because `z-nile/bin/git` is on `PATH` under `./zn dispatch`.
Consequences: Reverting both `fixture_test.go` edits restores sequestration, but if `f0530/check.sh` and `f0531/check.sh` then fail under `./zn dispatch` because `z-nile/bin/git` intercepts fixture `git` commands (unlike `port_cases_run_test.go:492`), the executor cannot keep the sequestered files unchanged and pass `check.sh` under dispatch without an owner decision. Reverting the edits on layer 1 also requires restacking and re-finishing the layers above it.
Recommendation: Revert `.trackers/z-nile/issues/active/f0530/acceptance/fixture_test.go` and `.trackers/z-nile/issues/active/f0531/acceptance/fixture_test.go` to `origin/main` so the sequestration check lists no modified acceptance files. If `./zn check f0530` or `./zn check f0531` then fails under `./zn dispatch` because `z-nile/bin/git` intercepts fixture `git` calls, stop and escalate to the user (`zz-execute` Stop conditions) rather than patching sequestered files during execution.
Erred: zz-execute
Upstream: z-design

### F2 [high] Committed `trace.md` skeleton was stale (`Commit: 1642928d` instead of top layer finish commit `2dae1b5a`)
Where: `.trackers/z-nile/rafts/active/R0306/trace.md:3` (commit `e535feb5fe`)
Evidence: Before this review filled `trace.md`, `./zn trace R0306 --check` failed with `row Commit, commit: table is stale (table names commit 1642928dcdaf8dc05bde3dcd500ce17c604e0c6d, but top layer finish commit is 2dae1b5a58ea0a32783a96394d5afb637b9d64a5)`. Commit `1642928dcdaf8dc05bde3dcd500ce17c604e0c6d` was an earlier pre-restack commit of `f0627`, whereas the current top layer finish commit is `2dae1b5a58ea0a32783a96394d5afb637b9d64a5`. (This review updated `Commit:` to `2dae1b5a58ea0a32783a96394d5afb637b9d64a5` and filled all cells so `./zn trace R0306 --check` now exits 0 with `ok: R0306`.)
Critique: Per `zz-review` Final mode step 2, a stale `Commit:` line in the committed skeleton indicates commits came after (or replaced) the commit the table was generated from and must be reported. Leaving `trace.md` pointing at a pre-restack commit causes `./zn done` to reject the trace.
Consequences: Fixing F1 and F3 will produce a new top layer finish commit SHA, so `trace.md` will become stale again unless its `Commit:` line (and any shifted line citations) is refreshed after the fix layers are restacked and finished.
Recommendation: After fixing F1 and F3 and re-finishing the stack, update `Commit:` in `.trackers/z-nile/rafts/active/R0306/trace.md` to the new top layer finish commit and verify `./zn trace R0306 --check` prints `ok: R0306`.
Erred: zz-execute
Upstream: none

### F3 [medium] f0531 C6 (post-ruling candidate append failure) has no unit test in `approve_test.go`
Where: `z-nile/go/internal/cmd/approve/walk.go:537-544` (missing test in `z-nile/go/internal/cmd/approve/approve_test.go`)
Evidence: `f0531.md`'s Design (`C6`), Test plan (`C6 by a unit case in approve_test.go (an append that fails after the ruling)`), and Implementation step 4 (`with unit cases in approve_test.go (C6's failing append among them); add --taste to internal/boundcmd's valuedOpts with a case in its test`) specify a unit test for the post-ruling `AppendCandidate` failure branch (`walk.go:540-542`). Neither `z-nile/go/internal/cmd/approve/approve_test.go` nor `z-nile/go/internal/boundcmd/*_test.go` was updated in `git diff origin/main...HEAD`, leaving C6 untested.
Critique: `f0531/acceptance/ruling_test.go` exercises pre-ruling `CheckCandidatesPath` refusal (C2), not a post-ruling `AppendCandidate` failure (C6). Without a unit test on `walk.go:540-542`, a defect that swallows the append error or prints the wrong manual-recovery line goes undetected.
Consequences: A unit test can trigger C6 deterministically without modifying production code by pre-creating `<mainRoot>/.cache/taste-candidates.md` as a read-only (`0o444`) regular file so `CheckCandidatesPath` passes while `AppendCandidate`'s `O_WRONLY` open fails; it must call `t.Parallel()` (or carry `// serial:` per `modtest`) and restore permissions on cleanup so `t.TempDir()` removes it cleanly.
Recommendation: Add a unit test in `z-nile/go/internal/cmd/approve/approve_test.go` that pre-creates a `0o444` regular file at `<mainRoot>/.cache/taste-candidates.md`, runs `approve --ruling ... --taste "<rule>"`, and asserts that `rulings.tsv` was written, the command exits non-zero, and stderr contains `the ruling is written, but its taste candidate is not` and the exact candidate line; also add a `--taste --apply` unit case in `z-nile/go/internal/boundcmd/` per f0531 Implementation step 4.
Erred: zz-execute
Upstream: none

## Code mode checks summary
- **Correctness**: `internal/briefs`, `internal/taste`, `internal/cmd/taste`, `internal/handoff`, `checkdesign`, `land`, `approve`, `stop`, `done`, `guardutil`, `trace`, `dispatch/prompt.go`, `taste.md`, and all skill/README/template edits match the four designs and pass all member `check.sh` and RC1–RC6 checks (`TestCollectHotParityWithCollect` flaked once under parallel load and passed in 0.96s on re-run).
- **Sequestration**: **fail** — see F1 (`f0530/acceptance/fixture_test.go` and `f0531/acceptance/fixture_test.go` modified).
- **Weak tests**: **fail** — see F3 (f0531 C6 untested). Otherwise unit and acceptance tests cover positive, negative, boundary, and hostile cases.
- **Design adherence**: matches all four designs (with documented deviations for c0524's retired watch files and normal-risk fixture docs in `wave_a3_test.go` / `porttest`), except F1 (undisclosed sequestration edits) and F3 (omitted unit test for C6).
- **Architecture rules**: pass (`zz-arch`: stdlib-only pure packages, one reader per format, exported identifiers documented, `gofmt`/`go vet` clean, no Luau added).
- **Performance**: pass (single-pass text scans, batched `git cat-file`, no O(n²) loops).
- **Repository safety**: pass (`cachepaths.luau` entries reviewed; no guard weakened; no real-repo writes; no signal/kill calls).
- **Lessons / Ruling line / Bounded commands / Overrides / Mutants / Avoid list / Taste**: pass (no `shipped:`/`Ruled (user` ruling lines added; no unbounded commands; no promoted acceptance specs edited; `[gate] mutants = "suspended"` on `origin/main`; no Avoid list or `taste.md` violations).
- **Unreviewed designs (`f0530`, `f0531`, `f0504`, `f0627`)**: `f0504` is appropriately `easy`; `f0530`, `f0531`, `f0627` are appropriately `normal` (no `Level:` raise warranted; the `fixture_test.go` `PATH` defect in `f0530`/`f0531` is attributed via `Upstream: z-design` in F1).

## Judged criteria (final mode)
none (all four tickets list `none` under `### Judged`).

Verdict: changes
