# Review 001: R0252 (final mode)
Inputs: HEAD `ddf0230b9` (top layer finish `af52b0f87`, merge base `f09d8a7ac`, `origin/main` `70a5c4518` at the time of writing, after `./zn sync --fetch`); `git diff origin/main...HEAD`; `R0252.md`, `trace.md` (filled in this review), the raft's `check.sh`; f0512's document, `check.sh`, `acceptance/optimistic-done.spec.luau`, `guesses.md`, `approval.md`, `harvest.md`, `mutants.md`, `results.txt`, `idea-review-001.md`, `design-review-001.md` to `design-review-003.md`; `./zn capture f0512`; the eight changed engine files in full context (`cmd.done`, `cmd.approve`, `approvewalk.apply`, `work.forRaft`, `workread.collect`); `z-nile/tests/tooling/stageproof.spec.luau` and `approveland.spec.luau`.

Run by me:
- `./zn trace R0252 --check`: `ok: R0252` on the filled table.
- `./zn check f0512`: 4/4 criteria passed (AC1 to AC4).
- `z-nile/check.sh --affected`: 2434 passed, 1 failed, 375 spec files. The failure is `tests/acceptance/f0475/setup-doctor.spec.luau:186`, `t.expect(elapsed < 1.0)`, a wall-clock limit on `setup.sh --doctor`; the run had waited 1121 s behind another checkout's gate and the machine was loaded. Run alone afterwards the spec passed 1/1. The raft touches neither `setup.sh` nor the doctor. After its summary line the run was stopped by the caller's CPU limit (`--cpu 1800 s, used 3420.5 s`, exit 125), so the author's own gate run is still the one that counts.
- Mutant spot-check in a scratch clone under `$TMPDIR` (removed afterwards): see F1, F2 and F4.

### F1 [high] `done` can ignore the proof's tree and every spec still passes
Where: `z-nile/engine/main.luau:6374` and `z-nile/engine/main.luau:6518-6519` (the two `stageproof.matches` calls in `cmd.done`); `acceptance/optimistic-done.spec.luau:349-373`; `mutants.md` Rule 8; f0512.md:34 (S4) and f0512.md:128 (Rule 8).
Evidence: In a clone of `ddf0230b9` I replaced `curTree` in both calls with `if existingProof then existingProof.tree else nil`, so `done` believes whatever tree the proof names. `optimistic-done.spec.luau` passed 6/6, `stageproof.spec.luau` 4/4 and `approveland.spec.luau` 2/2. The one fallback case moves `origin/main` (spec lines 354-360). The other half of S4's "otherwise", a non-approval file changed after staging, is checked only on the pure function (`stageproof.spec.luau:63`), which the wrong argument never reaches. No other spec in the repository stages a raft.
Critique: This comparison is what makes skipping `check.sh` and the merged-tree gate safe. With the defect above, a ruling written into the raft document, a guess or a review answer committed after `done --stage` lands on the old proof with nothing run. The tempting fix is one more pure case in `stageproof.spec.luau`; it cannot fail on this mutant, because the wrong value is built in `cmd.done`.
Consequences: The case has to go through `done`, so it needs a fixture raft that is staged and then changed in a way that keeps the layer finished and the trace current. The acceptance spec is sequestered, so the case lives in a new tooling spec with its own watch file, and adds one staged-raft fixture to the fast tier (the acceptance spec takes about 75 s for five rafts). The same change must also turn `work next` back to `stage`, which is `workread`'s own comparison and equally unpinned.
Recommendation: Add a tooling spec that is not sequestered (for example `z-nile/tests/tooling/stage-stale-tree.spec.luau`) with one case: stage a reviewed raft, then commit and push a change to a file `trace.isAllowedAfterTrace` accepts other than `staged.md` and `approval.md` (the raft's own `<R-id>.md`, `z-nile/engine/trace.luau:511`). Assert that `work next` answers `stage` again, and that the `done` started by `./zn approve` prints no `staged proof matches` and runs the stub gate exactly once. Add the mutant to Rule 8's row in `mutants.md` with its recorded run. Do not edit the sequestered spec.
Lesson: zz-test/pin-fail-safes-where-they-act
Erred: zz-execute
Upstream: z-design

### F2 [high] `done --stage` can skip the raft's `check.sh` and every spec still passes
Where: `z-nile/engine/main.luau:6385-6390`; `acceptance/optimistic-done.spec.luau:19-20` (every fixture `check.sh` is `check "AC1: ok" true`); `mutants.md` Rule 5; f0512.md:31 (S1) and f0512.md:125 (Rule 5).
Evidence: In the same clone I changed `if staging or not preProofValid then` to `if not staging and not preProofValid then`. All 12 cases of the three specs passed (run together with F1's mutant). The failing-stage case fails the stub gate, never `check.sh`, and nothing counts a `check.sh` run. With this defect a staged raft lands with its `check.sh` never run: staging skips it, and `done` skips it because the proof matches.
Critique: S1 says staging runs every `done` check but the approval check and the push. The raft's `check.sh` is the only runner of each member's `check.sh`, and so of the slow-tier guards (this ticket's AC4 runs nowhere else). The tempting fix is to assert that `=== R0010 check.sh` appears in the output of a passing stage: that pins a print, and a mutant that prints and ignores the result passes.
Consequences: The case needs a raft whose `check.sh` fails on a `check` line while `checkpaths.lintItem` still passes, so that the script is what fails. `check.sh` runs before the merge, so the state to pin afterwards is: nothing merged, no `staged.md` on disk or on the layer, the gate log unchanged, the worktree clean on the layer branch.
Recommendation: In the same new spec add a case: a reviewed raft whose `check.sh` has a failing `check` line; `./zn done <R-id> --stage` exits non-zero naming `check.sh failed`, writes and pushes no `staged.md`, leaves the stub gate's log count and `git status --porcelain` unchanged, and `work next` still answers `stage`. Add the mutant to Rule 5's row with its recorded run.
Erred: zz-execute
Upstream: z-design

### F3 [medium] `work next` and `done` take the raft's members from different places, so a raft with an approved emergent member is asked to stage for ever
Where: `z-nile/engine/workread.luau:848-855` (member folders from `byId`, which `workread.collect` builds from `git ls-tree origin/main`) against `z-nile/engine/main.luau:6352-6355` (`layergit.orderedMembers`, the worktree's issues whose `raft:` names the raft).
Evidence: Read, not run. An emergent issue exists only on the raft's branch (zz-rules skill: an emergent `new issue --raft <R-id>` pushes a counter-only commit "and then work locally"), so `byId` has no entry for it and `stagedOf` leaves its folder out, while `done --stage` excludes its `approval.md` from the hash. Once that member has an `approval.md` on the top layer (a `Lands: approved` raft needs one for every ordered member, `main.luau:6272-6287`), the two hashes differ: `done --stage` finds its proof matching and prints `already staged`, and `stagedOf` returns false. `work.forRaft` then answers `stage` on every call while another member waits for approval or `ZN_DISPATCH` is set (`z-nile/engine/work.luau:656-660`) and never reaches `wait`. `workread` already reads a member's folder by its conventional path elsewhere for this reason (`readActiveMemberAt`, `workread.luau:685`).
Critique: The proof is one rule computed in two places from two member lists. Nothing lands wrongly, but a worker, and a headless one above all, loops between `stage` and `already staged`. The tempting fix is `{fact.root}/issues/active/{mid}` in `stagedOf`: that still depends on `fact.issues` naming the emergent member and leaves two derivations.
Consequences: A shared derivation has to work from a commit alone, since `workread` has no worktree: the member folders are the `issues/active/<id>/` folders of the raft's root whose document at that commit says `raft: <R-id>`. That costs one batched read of the root's active issue documents for each reviewed raft that has a `staged.md`.
Recommendation: Add one function (for example in `stageproof.luau`, taking the `ls-tree` text, a blob reader, the raft's root and id) that returns the member folders of a commit, and call it from both `cmd.done` and `workread.stagedOf` with the commit each one hashes. Cases: pure, a member present only in that commit with an `approval.md` is excluded and a non-member's is not; through `workread`, a staged raft with an approved branch-only member answers `wait`.
Erred: zz-execute
Upstream: z-design

### F4 [low] `mutants.md` names the wrong case for Rule 5 and records one result for two mutants in a row
Where: `.trackers/z-nile/issues/active/f0512/mutants.md`, Rule 5's row, and the rows of Rules 1, 2, 4, 5, 6, 7 and 8.
Evidence: Rule 5's mutants are "omit the `already staged` short-circuit" and "omit `layergit.notePushed` after the staging push". The row names the failing-gate case (`optimistic-done.spec.luau:282`), which ends before either line runs; the assertions that fail on them are at spec lines 320-327 (idempotent retry) and 363-371 (`restack --continue`). Seven rows join two mutants with "or" under one `killed`, so the file does not say which was run. I ran Rule 7's second mutant (drop `ZN_APPROVE_NO_DONE` in `approvewalk.luau`): it is killed, by a crash at `z-nile/engine/approvewalk.luau:1353` (`store.readFront` of a document the child's `done` had moved), not by an assertion about deferring `done` to the end of the batch.
Critique: The next audit cannot tell which mutant each `killed` stands for, and F1 and F2 show two plausible ones were never listed.
Consequences: none
Recommendation: One mutant to a row, each with the case that fails on it and its recorded run; Rule 5's two mutants name the idempotent-retry and the restack cases.
Erred: zz-execute
Upstream: none

### F5 [low] `trail.isDoc` still counts `staged.md` as the raft's document
Where: `z-nile/engine/trail.luau:70-104` (not in the diff); f0512.md:151 (the exhaustive lists).
Evidence: Read, not run. `trail.isDoc("staged.md")` is true: the name is missing from the exclusions that hold `trace.md`, `approval.md`, `guesses.md` and `rework.md` (f0465 added `rework.md` there). An item's history is read through it (`trail.luau:153`, `:196`, `:464`; `z-nile/engine/who.luau:27`), so from the first stage on the raft's folder has two "documents" and every stage commit counts as a change of the raft's document. I found no wrong output by reading, which is why this is low.
Critique: The Design lists the exhaustive lists it updated and this one is not among them.
Consequences: none
Recommendation: Add `staged.md` to `trail.isDoc`'s exclusions with a case `trail.isDoc("staged.md") == false` in `stageproof.spec.luau`.
Lesson: zz-rules/exhaustive-lists-name-new-things
Erred: z-design
Upstream: zz-review

### F6 [low] `done --stage` on a detached HEAD commits the proof on `origin/main`'s commit, and a failed push names no way out
Where: `z-nile/engine/main.luau:6209-6216`, `:6417`, `:6460-6468`, `:6572-6585`.
Evidence: Read, not run. `done` accepts a detached HEAD at the top layer's commit. There `layerBranch` is empty, so after the rehearsal `rollback()` leaves HEAD detached at `origin/main` and the `<R-id>: stage` commit is made on main's commit; the push to the layer is then refused as not a fast-forward, and with no origin the command prints `staged` while the layer has no proof. Separately, when the push fails after a normal stage, the stage commit stays local, the message names no next command, and the next `./zn done <R-id> --stage` refuses with "done checks the commit it lands", because HEAD is now ahead of the published layer.
Critique: Both are rare. f0512.md:152 says every refusal names the next command.
Consequences: A refusal of a detached HEAD must apply to `--stage` only, so plain `done` keeps today's behaviour. Undoing the local stage commit on a failed push must leave `staged.md` neither committed nor on disk, so a rerun starts clean.
Recommendation: Refuse `--stage` when HEAD is on no branch, naming the top layer to switch to. When the staging push fails, undo the local stage commit and remove the file before failing, and say that `./zn done <R-id> --stage` can be run again. One case for each in the new spec.
Erred: zz-execute
Upstream: z-design

## Code checks
- **Correctness**: Findings F3 and F6. Otherwise the paths I walked hold: the proof's tree is hashed from the published top layer and excludes only the raft's `staged.md` and the members' `approval.md`; `done` re-evaluates the proof on each attempt against the main commit it merged onto, so a lost push race re-gates; a `promoted` proof never satisfies an `affected` run; `approve` reaches `cmd.done` only after its own agent, dispatch, session and terminal refusals, and only for an active issue; `--apply` passes `ZN_APPROVE_NO_DONE=1` to each child and lands after the loop. `runCheck` moved from before the approval checks to after the trace check, as the Design's step order says; the gate's `done` specs pass with it. Runs are listed at the top.
- **Sequestration**: The command lists one line, `A .trackers/z-nile/issues/active/f0512/acceptance/watch.txt`: the watch map `./zn finish` writes for the ticket (zz-test skill, Capture). `check.sh` and `optimistic-done.spec.luau` are unchanged from `origin/main`. Pass. No check here judges sequestered files against a prep commit, so there is no `Prep reference:` line.
- **Weak tests**: F1 and F2, both confirmed by a run. The new specs use no wall clock and no randomness (`when` is rendered from the clock and never asserted). `approveland.spec.luau` and `stageproof.spec.luau` assert on public results and have negative cases.
- **Design adherence**: The diff matches the Design section by section: the five-key `staged.md`, the three allow-lists, `--stage` in `flags()` and the usage text, the idempotent short-circuit, `notePushed` after the stage and approve pushes, `store.find` for the raft, the unchanged last line of `count()`, the three skill edits. Every changed source file is in Touched modules. The Design's `work.Action` does not exist as a type (`action` is a `string`), so nothing was owed there. No deviation drops an outcome.
- **Architecture rules**: `--!strict` first in the new files; `stageproof` and `approveland` are pure; `main.luau` gained no top-level local (both modules are required inside the commands); no `while` or `repeat` loop was added. Format, lint and type check passed in the gate.
- **Performance**: `stagedOf` adds four small git calls and one `ls-tree -r` hashed in Luau for each active raft whose final review is approved, on every `workread.collect`. `--apply` calls `workread.collect` once for each raft it touched. Acceptable. One thing the owner should know, and no finding because the capture's S1 and S4 key the proof to `origin/main`'s HEAD: every landing on main unstages every waiting raft, so `work next` asks for `stage` again and reruns `check.sh` and the gate each time main moves.
- **Judged criteria**: none (the ticket has no Judged or Observed criterion).
- **Repository safety**: Pass. The diff's only `.trackers` acceptance change is `watch.txt`. The two new tooling specs are pure and write nothing. The sequestered spec works in `.cache/f0512-optimistic-done` through `trackerfix` and `fixture`. `check.sh` runs only `lune run tests/run`. No fence, hook or guard file is in the diff, and no spec sets a `PICKMAN_TEST_*` or `PICKMAN_FENCE_*` variable (`PICKMAN_DONE_GATE=1` only adds the gate). I went through the zz-test skill's "Caught only by review" list line by line and nothing in the diff meets it.
- **Everything in the first round**: the whole diff was judged; nothing is held back.
- **Lessons**: Searched `./zn lessons` on done, gate, proof, approve, rollback, mutant, stub, fixture, members, emergent, exhaustive, env, hash, worktree and idempotent. F1 repeats `zz-test/pin-fail-safes-where-they-act`; F5 repeats `zz-rules/exhaustive-lists-name-new-things`. The diff adds no lesson file, and `harvest.md` cites only lessons that exist.
- **A ruling line in the diff**: none. The only `shipped:` strings added are spec case names in `results.txt`.
- **Bounded commands**: The diff's specs start `./zn` through `fixture.exec` and `trackerfix.tr`, and `script` and `yes | script` pipelines that end with the command; nothing uses `nohup` or `setsid`, and no `check.sh` runs a bare probe. The Verification log names only spec runs and the static tools. My own clone and edits ran through `./zn run`.
- **Overrides**: The diff changes no promoted acceptance spec. The `Overrides:` line names `f0399/land.spec.luau` and `f0465/rework-code.spec.luau` through c0525, which has landed (`291309fd4`), and both pass in the gate (18/18 and 2/2). Pass.
- **Mutants**: `mutants.md` has a row for each of the eight rules. F1 and F2 are missing mutants that survive, F4 is about the rows themselves.

## Design checks (f0512)
f0512 is `risk: risky` and has a passing `design-review-003.md`, so its design is not judged again and no `Level:` line is needed. Scope: the document's Problem and Solution are the capture's, word for word (`./zn capture f0512`, capture `83482d562`); `depends_on` gained c0525. `guesses.md` holds G1 (the risk level, with its reason), and I found no judgement call in the diff without one.

## Trace
`trace.md` is filled and `./zn trace R0252 --check` passes. The acceptance spec's and two of the tooling specs' cases are written as a multi-line `it(`, and the checker reads a case name only from a one-line `it("…")` (or from a `::` name with no comma), so those cells cite the ticket's `check.sh` line and name the case in words; the three one-line cases of `stageproof.spec.luau` are cited directly. AC5 and AC6 are the `none` lines of the Judged and Observed headings and are marked vacuous.

## Judged criteria (final mode)
none

Verdict: changes
