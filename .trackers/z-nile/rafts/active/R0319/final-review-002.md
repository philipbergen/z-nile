# Review 002: R0319 (final mode)
Inputs: HEAD 6870e779d on `R0319/1/c0524`; finished layer a0ac1e0c2 (the round-1 fixes squashed into it); merge base 6cf6759c3; origin/main 6955d2bd3 after `./zn sync --fetch`, and 52ec40eb0 by the end of the review. Read: `final-review-001.md`, `final-refute-001.md`, and `git diff c5427d34b HEAD` (67 files, +1,677 / −1,253), which is everything that changed since the tree round 1 reviewed. The fix commits (9fc7e72d3, 1348479a4, 908fd1f2c, f3d8674e2, 3fe6ea548, e6caf9b57, de7b99719) are still in the object store; the squash adds only refreshed watch files, `results.txt` and spend rows to them. Also read: `c0524.md` (the new log entry and the Overrides line), `guesses.md` G13 to G21, the owner's `answered-1.md` and `answered-2.md`, and PR #1396's description. Reviewer model: claude-fable-5-2 (`./zn model final-review --for R0319`; the builder's model is recorded as a guess, so same-model is not reported). Round 2 of 3 (risky). This round checks the answers only.

Run by me on 2026-12-16 (Pacific time):
- `./zn trace R0319 --check`: `ok: R0319`, no stale line. `./zn watch-check` and `./zn reach-check`: exit 0.
- `ZN_PROOF_CACHE=off ZN_LUAU_SPECS=run z-nile/check.sh --affected` (the command that stopped at "go test FAILED" in round 1): the Go stage passes (205.7 s), and the spec stage ends `1315 passed, 9 failed, 362 spec files`.
- `ZN_PROOF_CACHE=off ZN_STATIC_CACHE=off ./zn check c0524`: 8/8 (see the environment note for the first attempt).
- Three mutants of the fixes, in a `.cache` copy of `z-nile/go`, under `./zn run --time 600` and `pickman_signal_jail`.

Environment note, not a finding. This dispatch session inherited `GOCACHE` and `GOMODCACHE` pointing at a folder under `$TMPDIR/cursor-sandbox-cache/`, which the spec jail does not let Go open. Two of the nine failing spec files (`tooling/live-runner-build`, `d0603/gate-wiring`) and AC2 on the first `./zn check` fail only on that path ("operation not permitted"). With the two variables unset, the two files pass 7/7 and the check passes 8/8. `goenv.sh` takes an exported `GOCACHE` as given at the merge base too, so this is not the raft's.

## The answers to round 1

- **F1 (fifteen untouched specs red on the branch): the fix is real; the owner's decision it rests on is still open.** The other seven failing files of my unsuspended run are exactly round 1's base-red list: `c0120/runner-home`, `c0266/docs`, `c0520/proc-fsx`, `c0585/go-runner`, `f0459/delegation-docs`, `tooling/lock-start-ids`, `tooling/run-guard-relaunch`. Every narrowed spec passes in that run: `c0060/retrofit` 3/3, `c0172/narrowed` 1/1, `c0302/fixtures` 4/4, `c0322/expectation` 1/1, `c0447/overrides` 2/2, `c0474/review-table-checks` 1/1, `c0500/{promoted-specs,tooling-specs,isolated-pins}` 2/2 each, `c0613/gate-proof-cache` 2/2, `c0614/{home-static-cache,luau-incremental}` 2/2 each, `tooling/slow-tier` 4/4. AC8 passes. What I checked by reading:
  - The rows dropped from the three list specs each name a file that exists at the merge base and is gone now (c0001/tracker-lifecycle, c0006/clone, c0007/changed, c0073/board-stats, c0107/keep, c0120/docs, c0074/done-gate, c0120/promote-home).
  - The `z-nile/check.sh` change (`-x ./zn` in place of the Go source folder, lines 277 and 295) changes nothing in the real repository, where both are true. A `./zn` that fails still falls back to whole folders and to `MISS`.
  - The c0500 lineup driver is the old `promoted-specs` driver moved to `c0500/lineup.luau` with six new checks. The negative cases of `tooling-specs` (invalid TOML, xhigh, same family) run against those checks and pass, so the checks do fail on a broken table.
  - The four retired pins each have no subject left: every file they pinned is deleted (c0114/classified; c0369/approve-branch and approve-main; c0120/check-paths; c0117/models, c0474/pin-scope and tooling/models-pin). The rules behind c0572's pin live on in Go (`guardutil_test.go:295-304` for the 900 s and 2400 s defaults, `c0500/lineup.luau:263-265` for the settings invariants).
  - Round 1 asked for an escalation, and the author recorded guess G20 instead. Nothing unapproved can land on it: `./zn approve c0524 --check` fails until the owner approves the changed contract and the new guesses. The owner should see one contrast when deciding: Q1's answer said "Do not retire any of the eleven", and G20 retires four specs outside the eleven. For c0572 a narrowing was possible, as `c0322/expectation` was narrowed (pin the Go text that holds the same rule); for the other three I see none.
- **F2 (invalid UTF-8 written as U+FFFD): fixed.** `f0481/refresh-approvals` passes 1/1 unchanged. With the check in `encodeFacts` switched off, `TestFactsRefuseInvalidUTF8` fails on all five assertions (`livefacts_test.go:397` to `:414`, the last showing the rewritten file). The walk covers every type the three facts structures hold (strings, maps, `json.RawMessage`).
- **F3 (Go tests read the session's gate switches): fixed.** The gate's Go stage and AC7 both pass with the switches off. With the nine names taken out of `gittest.isolated` again, both new round-trip tests fail as round 1's did (`cmd_test.go:220: ... "SKIP\n"`, `staticcache_test.go:209: ... "MISS\n"`). No test in the module sets one of these names in the process environment and expects a fixture to inherit it.
- **F4 (sequestered files changed, part of it unruled): the record is fixed; the approval is the owner's.** The six quoted answers in `c0524.md:802-818` match `answered-1.md` and `answered-2.md` word for word (the files mark the letter in bold). The six unruled changes are listed one by one there and in the PR description. `check.sh` has not changed since round 1. The sequestration diff still lists `M check.sh`, `M acceptance/overrides-guard.spec.luau` and `A acceptance/watch.txt`, and `./zn approve c0524 --check` exits 1: "c0524's contract changed since approval: check.sh, guesses, overrides-guard.spec.luau". The guard gained sixteen more entries in this round (twelve overrides, four retirements) plus `slow-tier` and its renamed case, all under F1.
- **F5 (reach-check passes on a symlink or an unreadable folder): fixed.** With the symlink branch switched off, `TestALinkOrAnUnreadableFolderFailsClosed` fails for all four folders (`reachcheck_test.go:119`, exit 0 and no output). The unreadable-folder case holds by reading: a walk error now goes to `fail`, where it went to a visit that only tested the suffix. `./zn reach-check` passes on the tree, and every gate-driving spec passed in the unsuspended run, so no fixture relied on a link there.
- **F6 (five tracker formats read by private Luau copies): refutation accepted.** `c0524.md:449` does say "one reader per language side ... the done-tree rules stay with their Luau owners (G9)", and the two moved functions cannot run without the readers they call. Round 1 was right that no guess named the readers; G21 now does, and the owner sees it at approval. `c0613/done-proof-reuse` passes 2/2 in my run. The parity test round 1 offered as a second option was not added; I do not re-raise it, since the design allows the two sides and the spec holds the rules end to end.
- **F7 (light path and the build scripts): fixed.** The three files are in `lightProtectedFiles` with a test; `deliveryutil` passes.
- **F8 (judgement calls without a guess): fixed.** G13 to G19 name each call round 1 listed, and the log holds what was only in `.cache/c0524-work/`.
- **F9 (three places naming the deleted engine): fixed.** `board` has one template path and a test that a template at the old place is not read. Nothing reads the old place: what still names `z-nile/engine/board.html` is the comment in `render.go:20`, the test that proves it is not read, and tracker records.
- **F10 (a plain failure reported as the CPU limit): refutation accepted.** The merge base's `bounded.pl` comment says the Rokit shim turns `SIGXCPU` into exit 1, `run.go:195-199` keeps that rule, and the classification is not this raft's. It was a low finding with no step at fault.

### F1 [low] The Verification log does not record the runs behind the round-1 fixes, or the second finish
Where: `.trackers/z-nile/issues/active/c0524/c0524.md:800-818`; `.trackers/z-nile/rafts/active/R0319/final-refute-001.md` (F1, F3).
Evidence: the log's last run entry is "`./zn finish c0524`, second run (finished as 724e9912e)". The layer is now a0ac1e0c2, and no entry records that finish, the unsuspended run, or the switches-off Go run. Round 1 asked for both in the log (F1: "put both outputs in the Verification log"; F3: "Record a run of `ZN_PROOF_CACHE=off ZN_STATIC_CACHE=off ... go test -count=1 ./...` in the Verification log"). The refute file gives counts for part of it ("14 files, 30 cases", "106 cases") and no unsuspended run of the whole affected set.
Critique: the claim that the fifteen specs are green again is the centre of a high finding, and the only whole-set run of it is this review's. The owner approves from the log.
Consequences: none.
Recommendation: append one log entry: the finish as a0ac1e0c2 with its result, and an unsuspended run (`ZN_PROOF_CACHE=off ZN_LUAU_SPECS=run z-nile/check.sh --affected`) with its summary line and its failing files, which should be the seven base-red ones. Mine is above if a rerun is not wanted: cite it as this review's.
Erred: zz-execute
Upstream: none

### F2 [low] In the narrowed `c0500/isolated-pins`, five of the nine marker rows share two markers
Where: `z-nile/tests/acceptance/c0500/isolated-pins.spec.luau:201-221`.
Evidence: rows 9, 10 and 11 (work-can, model-cmd, models-activities) all look for ``const newShape = ` `` in `guardutil_test.go`, and rows 8 and 12 for ``tomlText := ` ``. Before the cutover each row read its own spec file. Now, deleting the Go tests that took over model-cmd's synthetic cases leaves the case green as long as one `newShape` constant stays. The last line checks only the literal `../.models.toml`, in one test file.
Critique: the case says each spec keeps its isolated fixture, and it can no longer tell those five apart. Today it is true: no Go test reads the root `.models.toml` (the only reads are of a fixture's, in `setup_test.go`).
Consequences: none.
Recommendation: give each row a marker only that spec's Go form has (the name of the Go test function holding its synthetic cases), in the file that holds it.
Erred: zz-test
Upstream: none

## Checks applied to the changed lines
- Correctness: read every Go and shell hunk; ran the gate and the check as above. No defect found.
- Sequestration: unchanged in kind from round 1 (F4); the guard's new entries are named in the log, item 6.
- Weak tests: each new Go test is killed by its mutant; F2 above is the one weak spot.
- Design adherence and Overrides: every spec the fixes changed or deleted is on the Overrides line and in AC8's lists; AC8 passes.
- Architecture rules: F5's fix restores rule 7 for reach-check; F6 accepted as above.
- Performance: one reflection walk per facts file per refresh.
- Repository safety: the changed specs work in `.cache` fixtures; the lineup driver builds with `-overlay` and writes nothing into the module; no new signal call. My probes ran under `./zn run`.
- Lessons: the harvest is suspended on origin/main; `harvest.md` holds one-off lines only.
- Ruling line (11a): the diff adds no `shipped:` or `Ruled (user` line.
- Bounded commands: nothing in the changes starts an unbounded process.
- Mutants: suspended on origin/main (`mutants = "suspended"`).
- Evidence: F1 above.
- c0524 is already `risky`, so no `Level:` line.

## What the author's `## Open to the human` must carry
No high or medium finding is left for the author to fix. These are the owner's, and I do not rule on them:
- F4, with F1's part of it: the changed contract (`check.sh`, `overrides-guard.spec.luau`, `watch.txt`) and guesses G13 to G21, approved or not with `./zn approve c0524`. The decision inside it that is new since round 1 is G20: sixteen more guard entries, and four promoted pins retired, not narrowed.
- F6 and F10, as refuted findings: the reviewer accepted both refutations.

## Judged criteria (final mode)
none

Verdict: approve
