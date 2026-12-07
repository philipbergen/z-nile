# Review 002: R0252 (final mode)
Inputs: HEAD `ae9ac2a20` (top layer finish `d826d78a8`, merge base `f09d8a7ac`, `origin/main` `c030a228f` after `git fetch origin main`); `final-review-001.md`, `final-refute-001.md`, `harvest.md`, `R0252.md`, `trace.md`; the answers as `git diff af52b0f87 d826d78a8` (round 1's top layer commit is still in the object store; the fixes are folded into the layer's commit, so they have no commit of their own); `z-nile/engine/main.luau` (`cmd.done`), `layergit.luau` (`catBatch`, `stagedMemberDirs`), `stageproof.luau`, `workread.luau` (`stagedOf`, `tipsFor`, `highestTip`), `trail.luau`; `z-nile/tests/tooling/stage-stale-tree.spec.luau` and its watch file, `stageproof.spec.luau`; f0512's `mutants.md`, `results.txt` and `acceptance/watch.txt`. This is round 2: it checks the answers to round 1 and the lines they changed.

An earlier attempt of this round ended without a filed review: the dispatcher's run stopped on a commit that reached main during it. Its text is `review-attempt-1.md` in the dispatcher's state folder, and I read it. The layer was finished again after it (`c73af7909`, the commit the refute names, became `d826d78a8`): the member lookup became one batched read, the file removal after a failed push was taken out, and `mutants.md` gained rows. I judged the code as it is at `d826d78a8`, and every result below is from my own runs on it.

Run by me:
- `./zn trace R0252 --check`: `ok: R0252`, before and after I corrected the table's line numbers (see Trace).
- `./zn check f0512`: 4/4 criteria passed (AC1 to AC4, the slow-tier guard included).
- `lune run tests/run -- tests/tooling/stage-stale-tree.spec.luau tests/tooling/stageproof.spec.luau tests/tooling/approveland.spec.luau` from `z-nile/`: 11 passed, 0 failed (5, 4 and 2). `stage-stale-tree.spec.luau` took 56.6 s.
- `tests/meta/architecture.spec.luau`, `tests/meta/scanning-loops.spec.luau`, `tests/meta/bound-every-probe.spec.luau`, `tests/tooling/repo-fence.spec.luau` and `tests/tooling/cachepaths-shared-unit.spec.luau`: 15 passed, 0 failed.
- `stylua --check` and `selene` on the seven engine and spec files the answers changed: clean. `luau-lsp analyze` on the same files: no diagnostic.
- `./zn lessons --check`: ok (400 lessons, 4882 harvest entries).
- `z-nile/check.sh --affected`: not run. Each process of this session has a CPU limit of 1800 s, round 1's run of it used 3420 s and was stopped, and three other checkouts' gates were queued on the machine. The dispatcher gates the merge.
- Mutants, each in a scratch clone of `ae9ac2a20` under `$TMPDIR`, run through `./zn run` and removed afterwards. Every one fails on an assertion:
  - round 1 F1's mutant (both `stageproof.matches` calls in `cmd.done` given the proof's own tree): `stage-stale-tree.spec.luau:268`.
  - round 1 F2's mutant (`if not staging and not preProofValid then`): `:280`.
  - round 1 F3's defect, as the code now allows it (`stagedOf` reads the candidate documents at `origin/main` in place of the published tip): `:336`.
  - `stagedOf` taking the last layer of `fact.layers` before the highest tip: `:336`.
  - `trail.isDoc` without `staged.md`: `stageproof.spec.luau:267`.
  - no detached-HEAD refusal: `stage-stale-tree.spec.luau:424`.
  - no `git reset --hard HEAD~1` after a failed staging push: `:438`.
  - `staged.md` deleted after that reset: `:464` (`D .trackers/pickman/rafts/active/R0040/staged.md`).
  - `layergit.stagedMemberDirs` reading each candidate with its own `git show`: `:380` (expected 1 batch, got 0).
  - `stageproof.candidateDocPaths` accepting the backlog layout: `stageproof.spec.luau:185`.

## Answers to round 1
- F1 (`done` can ignore the proof's tree): accepted. The new case edits the raft's document after staging, pushes it, and asserts `trace --check` green, `work next` back to `stage`, no `staged proof matches` and exactly one gate run on the approve. The mutant fails (my run).
- F2 (`done --stage` can skip `check.sh`): accepted. The case fails on the `check` line of the raft's `check.sh` and asserts a non-zero exit naming `check.sh failed`, no gate run, no `staged.md`, a clean tree on the layer branch and `work next` still `stage`. The mutant fails (my run).
- F3 (two member lists): accepted. `cmd.done` and `stagedOf` call one function, `layergit.stagedMemberDirs`, each with the commit it hashes, and `stagedOf` reads the highest tip, as `unapprovedOf` does. The lookup is one `git cat-file --batch` of the root's active issue documents (9 here, of 311 issue documents in the root), which is what round 1 asked for. Both mutants fail (my runs).
- F4 (`mutants.md` rows): accepted. 23 rows, one mutant each; Rule 5's rows name the cases that fail on them, and the second mutants of Rules 2, 4, 6 and 8 are on rows of their own. One gap is new finding F2.
- F5 (`trail.isDoc`): accepted. `z-nile/engine/trail.luau:79` and the pin at `stageproof.spec.luau:267`; `R0252.md` records the added file.
- F6 (detached HEAD, failed push): accepted. The refusal applies to `--stage` only, sits after the commit comparison and names the layer to switch to. After a failed push the stage commit is undone by the reset alone, which is right in both prior states: a first stage leaves no `staged.md`, and a re-stage leaves the older committed proof and a clean tree. The case seeds both states and reruns the command after each (`stage-stale-tree.spec.luau:427-467`).

No answer was a refutation, so none is re-raised.

### F1 [low] The record of the F3 and F6 fixes describes code that is no longer there
Where: `.trackers/z-nile/rafts/active/R0252/R0252.md:37`; `final-refute-001.md:5` and `:8`; `z-nile/tests/tooling/stageproof.spec.luau:173`; `z-nile/tests/tooling/stage-stale-tree.spec.luau:6`.
Evidence: `R0252.md:37` and the refute's F3 name `stageproof.memberDirsOf(lsTreeText, readBlob, raftRoot, raftId)`. `git grep memberDirsOf` finds no such function in the engine: the lookup is `stageproof.candidateDocPaths`, `stageproof.memberDirsFromDocs` and `layergit.stagedMemberDirs`, and `catBatch` moved from `workread.luau` to `layergit.luau`, which neither file says. The refute's F3 says the fix "adds per-active-issue `git show`"; the code starts one `git cat-file --batch`, and a spec case fails when it does not. The refute's F6 says "ensured `staged.md` is removed from disk"; the code does not remove it, and the case fails at `:464` when it does. Every answer says `fixed c73af7909`, a commit that is on no branch now (`git merge-base --is-ancestor c73af7909 HEAD` fails): the layer was finished again as `d826d78a8`. The comment at `stageproof.spec.luau:173` still says `memberDirsOf`, and the header at `stage-stale-tree.spec.luau:6` still says the push failure reverts "local stage commit + staged.md".
Critique: `R0252.md` is the record that lands with the raft, and it names a function nobody can find. The changes made after the refute (the batched read, the removal that was taken out) are written down nowhere in the item. The tempting fix is to rewrite `final-refute-001.md`.
Consequences: This round quotes `final-refute-001.md` as it stands, so it must not change. `R0252.md` may change after the trace (`trace.isAllowedAfterTrace`), but it is part of the tree the staged proof hashes, so the correction has to be committed before `./zn done R0252 --stage`, or the raft is staged twice.
Recommendation: Leave `final-refute-001.md` alone. In `R0252.md`, "Addressed during execution", name the three functions that exist, say that `catBatch` moved to `layergit.luau`, and say that a failed staging push is undone by the reset alone. Correct the two spec comments. Say in the answer to this finding what changed between `c73af7909` and `d826d78a8`. No spec case is needed.
Erred: zz-execute
Upstream: none

### F2 [low] `mutants.md` states the one-batch rule and lists no mutant for it
Where: `.trackers/z-nile/issues/active/f0512/mutants.md`, the fifth row (Rule 2, `layergit.stagedMemberDirs`).
Evidence: The row's rule is "discovers active branch-only emergent members via one batch read in both `done` and `workread`". Its mutant is "read `memberDirs` from `origin/main`'s `byId`", which tests where the members come from, not how many reads there are, and can't be applied as written: `stagedOf` no longer takes `byId`. Two plausible mutants of the rule are on no row. I ran both and both are killed: each candidate read with its own `git show` fails at `stage-stale-tree.spec.luau:380`, and candidates taken from the backlog layout as well fail at `stageproof.spec.luau:185`.
Critique: The cases exist and fail; only the table is behind the code. The next audit reads the table.
Consequences: none
Recommendation: Add a row for each of the two mutants, with the case that fails on it and the result of the author's own run. Reword the fifth row's mutant to one the code allows (read the candidate documents at `origin/main` in place of the published tip; it fails at `:336`).
Erred: zz-execute
Upstream: none

## Code checks
- **Correctness**: nothing found in the changed lines. `stagedMemberDirs` gives no member when the batch read fails or a document can't be read, which leaves that `approval.md` in the hash, so the proof stops matching and the gate runs. `catBatch` keeps request order and an empty slot for a missing object, so documents and paths stay paired. `cmd.done` takes the members from the commit it lands, which the checks above it have made equal to HEAD with a clean tree. `stagedOf` uses `fact.layers` only when no tip is known. The detached-HEAD refusal is reached only with `--stage`. The stage commit is a plain commit of one file and consumes no ignored state, so the reset has nothing else to put back. Runs are listed at the top.
- **Sequestration**: the command lists one line, `A .trackers/z-nile/issues/active/f0512/acceptance/watch.txt` (the watch map `./zn finish` writes; it gained `z-nile/engine/trail.luau`). `check.sh` and `optimistic-done.spec.luau` are unchanged from `origin/main`. Pass. No check here judges sequestered files against a prep commit, so there is no `Prep reference:` line.
- **Weak tests**: none found. Ten mutants of the changed lines each fail on an assertion (my runs). The new spec reads no wall clock and no randomness. The process count is taken from a `git` stand-in on `PATH` that logs and passes on, the pattern `who-batch-failure.spec.luau` already uses on main; the `done` half asserts exactly one batch read and no `git show` of an issue document, and the `work next` half no `git show <sha>:` of one.
- **Design adherence**: the answers add no outcome and drop none. `z-nile/engine/trail.luau` is outside the Design's Touched modules and is recorded in `R0252.md`. That record's wording is F1.
- **Architecture rules**: `stageproof.luau` stays pure and `--!strict`: the reading is in `layergit.stagedMemberDirs`. `main.luau` gained no top-level local, and no `while` or `repeat` loop was added. `stageproof.frontRaftOf` is one more reader of a document's front matter beside `store.frontOf`, which `store.luau` calls the one reader (`workread`, `audit`, `checkdesign` and `closing` each have a copy already). It reads one key, both callers go through it, and a difference from `store.frontOf` can only leave an `approval.md` in the hash, so I raise nothing.
- **Performance**: the lookup is one process for each call, whatever the number of issues. One cost the owner should know, and no finding because round 1 asked for these cases and named the cost: `stage-stale-tree.spec.luau` takes 53 to 57 s here (four fixture rafts, each built, reviewed and staged), it is in the fast tier, and its watch list holds nine engine files, `main.luau` among them, so most tooling tickets' affected gates will run it.
- **Judged criteria**: none.
- **Repository safety**: Pass. The new spec works in `.cache/f0512-stage-edge-guards` through `trackerfix` and `fixture`. The `pre-receive` hook it writes is in the fixture's own bare origin and is removed before the case's assertions; the `git` stand-in is under the fixture's folder and only logs before it runs the real `git` with the same arguments and environment, so the fence's ceiling and guards still apply; the stub gate is the fixture's `z-nile/check.sh`. It sets `PICKMAN_DONE_GATE` and `GATE_LOG` only, no `PICKMAN_TEST_*` or `PICKMAN_FENCE_*` variable. No fence, hook or guard file is in the diff, and `repo-fence.spec.luau` passes with the new spec in the tree.
- **Everything in the first round**: this round raises only what is in the lines the answers changed.
- **Lessons**: searched `./zn lessons` on rollback, batch, reader, fixture, subprocess, record, refute and mutants row. `zz-test/rollback-cases-seed-each-prior-state` is met by the push-failure case's two prior states, and `zz-arch/a-rollback-puts-back-what-the-commit-consumed` does not apply (see Correctness). Neither finding repeats a lesson. `harvest.md` adds no lesson file, its six lines carry round 1's step lines, and `./zn lessons --check` passes.
- **A ruling line in the diff**: none added by the answers.
- **Bounded commands**: the new spec starts `./zn` through `trackerfix.tr` and a `script` command that ends with it; no `nohup`, `setsid` or bare probe. My clone and mutants ran through `./zn run`.
- **Overrides**: the answers change no promoted acceptance spec. Pass, as in round 1.
- **Mutants**: F2. Every other row names a case that exists; the rows for round 1's F1, F2, F3 and F6 fail on their mutants (my runs).

## Design checks (f0512)
Unchanged from round 1: f0512 is `risk: risky` with a passing `design-review-003.md`, so its design is not judged again and no `Level:` line is needed. `f0512.md` and `guesses.md` are unchanged since round 1.

## Trace
`./zn trace R0252 --check` passes. The table's `main.luau` ranges were 1 to 5 lines off the code at `d826d78a8` (the check only reads that a line exists), so they named neighbouring lines: for example `main.luau:6257-6268` for the staging block that is at `6262-6273`. I rewrote the code cells of P1, P2, S1 to S4, AC1 and AC4 to the lines at `d826d78a8`, added the detached-HEAD refusal (`main.luau:6217-6221`) to S1 and `workread.collect`'s call (`workread.luau:1623-1627`) to P1, and the check still passes. `trace.md` is the one file I changed in the tree. The cases of `stage-stale-tree.spec.luau` are written as a multi-line `it(` in a spec that is not the ticket's own, which the checker cannot cite, so no cell names them: S1's "every `done` check" is also proved by its F2 case, and S4's "otherwise" by its F1 case.

## Judged criteria (final mode)
none

Verdict: approve
