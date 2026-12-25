# Review 001: R0476 (final mode)
Inputs: 1ec6403ba1 (top layer 85ca73e8dc), .trackers/z-nile/rafts/active/R0476/R0476.md, .trackers/z-nile/issues/active/d0768/d0768.md, .trackers/z-nile/issues/active/d0768/check.sh, .trackers/z-nile/issues/active/d0768/acceptance/d0768_test.go, .trackers/z-nile/issues/active/d0768/explainer.html, .trackers/z-nile/issues/active/d0768/decisions.md, git diff origin/main...HEAD

### F1 [medium] Unit test TestDoneOnBaseKeepsNotLandedRefusalWhenOriginMainConflicts never asserts the base-not-landed refusal and fails earlier on approval
Where: z-nile/go/internal/cmd/done/done_conflict_test.go:56-104
Evidence: `TestDoneOnBaseKeepsNotLandedRefusalWhenOriginMainConflicts` creates a `deliverytest.New` repo whose `c0001.md` has `risk: normal`, no `approval.md`, and no `z-nile/settings.toml` (`pre_code_approval = "off"`). In `done.go:540-585`, the approval check runs before the `--on` base-not-landed refusal at `done.go:597-600` (`R0001 is built on R0000, which has not landed`). Because lines 97-103 only assert `!strings.Contains(errOut, "does not merge onto main")` and `code == 1`, the test passes even when `doneOn` exits early on approval or any unrelated fixture error, never exercising the base-not-landed refusal. Lines 58-59 also set up `marker` and `raftSh` writing to `marker` without ever reading `marker`, and unlike `TestDoneRefusesOriginMainConflictBeforeCheck` and `guards_test.go:refused`, the test does not verify `r.Snapshot()` is unchanged.
Critique: A negative-only assertion (`!contains(errOut, "does not merge onto main")` + `code == 1`) is a weak test that masks fixture bugs and regressions in the refusal path it claims to test. The author will be tempted to just add `strings.Contains(errOut, "has not landed")` without fixing the fixture's approval setup, which will immediately fail on `R0001 waits for approval: c0001`.
Consequences: Reaching `done.go:597-600` requires the fixture to clear the approval gate (e.g. writing `z-nile/settings.toml` with `[gate]\npre_code_approval = "off"\n`, or using `risk: easy` / an approval file) and to pass `RunCheck(raft)`. Once it reaches line 597, `errOut` deterministically contains `R0001 is built on R0000, which has not landed`, and `r.Snapshot()` confirms no refs or files changed.
Recommendation: Update `TestDoneOnBaseKeepsNotLandedRefusalWhenOriginMainConflicts` so the fixture clears the approval gate (e.g., write `z-nile/settings.toml` with `[tracker]\nmode = "in-repo"\n[gate]\npre_code_approval = "off"\n` before the initial commit), assert `strings.Contains(errOut, "R0001 is built on R0000, which has not landed")` in addition to `!strings.Contains(errOut, "does not merge onto main")`, assert `r.Snapshot()` is unchanged before/after `doneOn`, and remove the unused `marker`/`raftSh` setup (passing default `deliverytest.Options{}`).
Erred: zz-execute
Upstream: none

### F2 [medium] d0768 explainer.html has a stale contract hash and fails ./zn explain d0768
Where: .trackers/z-nile/issues/active/d0768/explainer.html:5
Evidence: Running `./zn explain d0768` exits 1 with:
```
explainer .trackers/z-nile/issues/active/d0768/explainer.html
contract 562abce2d83d36ca200db923c7c47e5fe45253ddd24c7c698af8f692ada12e93
- .trackers/z-nile/issues/active/d0768/explainer.html: explains contract 4ecddf63b6ef, not 562abce2d83d
```
When prep commit `ad44770b78` (`tracker: prep d0768`) fixed `check.sh` to strip the trailing `$` in `gotest()`, the contract hash changed from `4ecddf63b6ef...` to `562abce2d83d...`, but `explainer.html` was not updated. Because `d0768` is `risk: normal` with no `design-review-NNN.md`, final mode applies Design mode's explainer check (item 13).
Critique: Leaving a stale `zn-contract` hash in `explainer.html` breaks `./zn explain d0768` and causes approval/review tooling to warn that the explainer does not match the current contract.
Consequences: `explainer.html` is not sequestered (and is explicitly allowed as a post-finish issue file per `guardutil_test.go:598` and `trace_test.go:76`), so updating `<meta name="zn-contract" ...>` in the raft branch does not touch sequestered files or require re-prepping. The prose and Before/After SVGs in `explainer.html` still accurately describe the contract.
Recommendation: Update `<meta name="zn-contract" content="562abce2d83d36ca200db923c7c47e5fe45253ddd24c7c698af8f692ada12e93">` in `.trackers/z-nile/issues/active/d0768/explainer.html` and verify `./zn explain d0768` exits 0.
Erred: z-design
Upstream: none

## Checks summary (Code mode + Design mode for unreviewed d0768)
- **Correctness**: Verified `done.go:322-330` (`conflictOnto := mainSHA` with `preOntoBase` fallback when `preOntoPr == "main"`, preserving `OnlySpendConflict`, `checkOnto`, `forkBase`, and `--on` behavior) and `spendutil/bus_test.go:46-83` (reusing `cleanTestEnv(t)` and `runGit(t, tmp, env, ...)` and passing `env` into `WriteBusSpend`/`RowsForItem`). Ran `ZN_PROOF_CACHE=off ./zn check d0768` (4/4 PASS) and `z-nile/check.sh --affected` (GATE PASSED).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths lists only `A .trackers/z-nile/issues/active/d0768/acceptance/watch.txt` (generated by `./zn finish d0768` and required by `donetree.go:448`). Neither `check.sh` nor `acceptance/d0768_test.go` was modified on this branch.
- **Weak tests**: `TestDoneRefusesOriginMainConflictBeforeCheck` and `d0768_test.go` (AC1-AC3) are solid; `TestDoneOnBaseKeepsNotLandedRefusalWhenOriginMainConflicts` is flagged in **F1**.
- **Design adherence & Scope fidelity**: Matches `d0768.md` and capture commit `6bd80fc9cf` verbatim; `decisions.md` D1 records passing `env` to `WriteBusSpend`/`RowsForItem`.
- **Architecture rules & Performance**: Pure/adapter split preserved (`zz-arch`), zero extra git calls or allocations (`mainSHA` already fetched at `done.go:287`).
- **Repository safety**: All Go unit and acceptance tests run in isolated `t.TempDir()` fixtures under `pickman_signal_jail` with `@example.invalid` identities; no writes to the real repo; `sigguard` passed.
- **Lessons**: Checked `./zn lessons`; no existing lesson violated; `lessons_harvest = "suspended"` in `z-nile/settings.toml`.
- **Ruling line / Bounded commands / Overrides / Mutants**: No `shipped:` ruling lines; no unbounded commands; `Overrides: none` verified (no promoted specs modified); `[gate] mutants = "suspended"` in `origin/main:z-nile/settings.toml`.
- **Comprehension goldfish / Evidence verification / Code simplification**: Production changes are minimal and match all requirements; dead `marker` setup in `done_conflict_test.go` is covered in **F1**.
- **Avoid list & Taste**: No violations against `z-nile/README.md` Avoid list or `taste.md`.
- **Unreviewed design (`d0768`, `risk: normal`)**: Defect checklist, Producer/Consumer/Lifecycle Matrix, Unknowns & experiments, and acceptance checks are sound; stale `explainer.html` hash is flagged in **F2**. No `Level:` raise needed (`risk: normal` is appropriate).

## Judged criteria (final mode)
- none (d0768 has no Judged criteria)

Verdict: changes
