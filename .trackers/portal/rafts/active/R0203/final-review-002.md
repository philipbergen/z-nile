# Review 002: R0203 (final mode)
Inputs: round 2, answers only. `git diff origin/main...HEAD` at 1dfdbef9c (layer commit 33cd5e914, merge base 052520493); final-review-001.md, final-refute-001.md, R0203.md, harvest.md, trace.md; f0396.md, guesses.md, approval.md, provenance.md; `portal/tests/place/start-level-adapters.spec.luau`, `LevelPicker.luau`, `PickmanBests.luau`, `PlayButtons.luau`, `Main.client.luau`.

All three findings of round 1 are closed. One low finding is new: the raft document still tells the owner that the approval is missing, and it isn't.

## Round 1's findings
- **F1 [high], closed.** `approval.md` has a second row, 2026-12-14T07:50:12Z by Phil Bergen, whose hashes match the files in the tree (`place.spec.luau=46b298eb...`, and `guesses.md` with G5), and `provenance.md` has the matching `human:Phil Bergen` row. `./zn approve f0396 --check` exits 0, where round 1 saw it exit 1. This is option (a) of round 1's recommendation. `check.sh` and the four acceptance specs haven't changed since 61b8e45a4. I can't tell from the files who typed the command. `./zn approve` refuses to record without a terminal or under a dispatch, and the author's answers, written minutes later, still call the approval missing, which fits the owner running it separately.
- **F2 [medium], closed.** The new place spec has all six recommended cases and passes 6/6. I applied the eight surviving faults one at a time in my own throwaway clone, with the spec cache off. Each gave 5 passed, 1 failed, on an assertion in the case meant for it:
  - no `GetPlayers` loop: `expected 6, got nil`
  - `GetAsync` without `pcall`: the errors list is not empty
  - no `Parent` check: `expected nil, got 5`
  - `within` without `pcall`: `expected 0, got nil`
  - no wake on completion: `expected 1, got nil`
  - `LevelUp` drawn at `slots.down`: position not equal
  - arrow `Size` never set: `got nil`
  - `LevelDown` showing `▶`: `expected "◀", got "▶"`
- **F3 [low], closed.** The three lines are gone and `render()` stays. They are the only change under `portal/src` since 61b8e45a4. `PlayButtons.start` subscribes `draw` and then calls it, and `draw` reads the attribute through `LevelPicker.level`, so the label is right before `LevelPicker.start` runs. The arrows are drawn by the `render()` that stays.

### F1 [low] The raft document still says f0396's approval does not hold, after the owner recorded a new one
Where: .trackers/portal/rafts/active/R0203/R0203.md, `## Open to the human`, bullet F1
Evidence: the bullet says the approval "no longer holds (`./zn approve f0396 --check` exits 1 ...)" and asks the owner to choose (a) or (b). The approval row is from 23:50:12 PST on 2026-12-13, the bullet was committed at 23:53:36 (81392f0e4), and the check exits 0 on this tree. The bullet has no `Ruled (user, YYYY-MM-DD):` line, so `openlist.pending` still counts it.
Critique: the owner is asked for a decision that the approval has already carried out, and zz-execute stops a raft while a bullet there has no ruling. The tempting fix is for the author to write the `Ruled (user, ...)` line from the approval row, but that line quotes the owner, and an approval row is not the owner's words.
Consequences: the raft document may change after `trace.md` without making the trace stale. No code, spec, guess or contract file changes, so the approval keeps holding.
Recommendation: correct the bullet to say that the approval of 2026-12-14T07:50:12Z covers the files as they are and that `--check` exits 0, and ask the owner only to confirm (a) with a `Ruled (user, YYYY-MM-DD):` line. The author doesn't write that line without the owner's words.
Erred: zz-execute
Upstream: none

## Code checks
Round 1 covered the whole diff. These are the checks the answers could have changed.
- **Correctness**: on 1dfdbef9c, `./zn check f0396` passed 5/5, `z-nile/check.sh --project portal --affected` ended `GATE PASSED (affected)` with the new spec (6 passed) and the unit spec (9 passed) in the run, and `./zn promote-check R0203` ended `promote-check OK`.
- **Sequestration**: the diff still lists `M` for `place.spec.luau`, the two-line change of round 1's F1, now covered by the owner's approval. `A` for `acceptance/watch.txt` is the map `./zn finish` writes. Nothing else.
- **Weak tests**: the new spec runs the built place's real sources, uses a stub clock and no randomness, and has three failure cases (a failed read, a failed write, a player who left).
- **Design adherence**: no product behaviour changed, and G5 is still the only recorded deviation.
- **Architecture rules**: the new spec is in the place tier, which may load `@tests/lib/place`.
- **Performance**: unchanged.
- **Repository safety**: the new spec writes nothing and starts no process.
- **Everything in the first round**: no defect found in the changed lines, and none in the older ones that round 1 should have seen.
- **Lessons**: `harvest.md` covers all three findings with the same `Erred:` and `Upstream:` values, and `./zn lessons --uncovered R0203` reports every finding covered.
- **Ruling line**: the diff adds no `shipped:` or `Ruled (user, ...)` line.
- **Bounded commands**: the answers add no process, and my fault runs went through `./zn run`.
- **Regressions and the Overrides check**: no promoted spec is changed, so `Overrides: none` is still right.
- **Mutants**: round 1's gap is closed by F2.
- **Comprehension goldfish**: the answers removed only the three lines of F3, and no requirement went with them.
- **Evidence verification**: the refute file's eight quoted failures match my own runs, and 78ed74d0f, the commit it cites, was finished again as 33cd5e914 with identical files under `portal/`. `./zn trace R0203 --check` prints `ok: R0203`. OC1, the Studio check, still hasn't been run by a person, and the trace says so.
- **Code simplification**: nothing new.

## Judged criteria (final mode)
None: f0396 has no Judged criterion.

Verdict: approve
