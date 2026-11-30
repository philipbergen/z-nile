# Review 002: R0159 (final mode)
Inputs: top layer `R0159/1/c0458` at its finish commit 469c7d77de302a9f2044ece28b23436f37a96935 ("c0458: Collapse reviews and tighten caps") and 560c6da5d above it ("trace repointed"), on `origin/main` cfb11d220 when the review started; `final-review-001.md`, `final-refute-001.md`, `harvest.md`; the round's fix commits fc2a8ee6c, 613d6b665, de652875b, f4860c632, c1b81c8a2, 48828cb94, 46c66059f and 7a954f330 (`git diff a1bd16f13 7a954f330`: 27 files, +340 and -171); `c0458.md`, `R0159.md`, `trace.md`. This is round 2: it checks the answers to review 001 and the lines those answers changed.

## What I ran
- The re-finished layer is the fix chain and nothing else. `git diff --stat c7dd3b25b HEAD` (the rebased chain against the squashed layer) lists 29 files, all written by `./zn finish` or the trace commit: the watch files, `results.txt`, spend rows and `trace.md`.
- `z-nile/check.sh --affected`: GATE PASSED, 1693 passed, 0 failed, 232 spec files, lint 0 errors and 0 warnings, 188 s wall. Round 1 had 1689: the difference is the four new cases.
- `./zn check c0458`: 4/4 PASS.
- The sequestration diff: one line, `A z-nile/.tracker/issues/active/c0458/acceptance/watch.txt`, as in round 1.
- The slow tier, by path (`cd z-nile && lune run tests/run -- <paths>`), 19 of the 100 specs the change selects:
  - the two this round edited: `c0117/dispatch-cli.spec` 24/24 and `tooling/dispatch-guards.spec` 7/7;
  - the three the Verification log records as red for other reasons: 11 passed, 4 failed. `c0114/classified.spec` 2 cases ("two rafts share the slug capture-interview-and-idea-review: R0156, R0091"; `origin/main` holds both raft documents), `c0116/retired.spec` 1 case (it runs `classified` in its clone), `c0120/gate-homes.spec` 1 case (the stubbed full gate's `go test`; the diff holds no Go file). The causes are as recorded. The log's total says "5 failed in 3 files"; its own list and my run give 4;
  - 14 near the lines the fixes touched (`c0068/stop`, `c0239/stop`, `c0074/done-gate`, `c0043/rounds`, `c0008/done-order`, `c0069/prompt`, `c0115/prompt`, `c0072/land`, `c0117/control-cli`, and the tooling specs `trace-land`, `stack-land`, `idea`, `ready-members`, `board`): 110 passed, 0 failed.
- Mutants of the fixes. I made a copy of the layer under `.cache` with its own repository (committer `@example.invalid`), changed one line per run, and ran the specs there through `./zn run`. The copy is removed. Two are the author's claimed kills and both die (the answers to F4 and F7 below). Four survive: M1, M2 and M3 in F2 below, M4 in F3.
- `./zn rounds R0159` (prints the final review's line), `./zn rounds R0159 --kind code` (prints the history line), `./zn model final-review --for R0159` (exit 0, and the guess note on stderr; R0159 is not marked light).
- `./zn trace R0159 --check`. It passed at the start. The check cannot see a cell that cites the wrong line, so I read every cited line again. The round's fixes had moved nine source lines that 13 rows cite, and those cells still held the old numbers. I re-pointed them in `trace.md`: `work.luau` 431 to 441, 491 to 501, 704 to 714 and 1910 to 1920; `lightgit.luau` 189 to 198 (and `lightgit.members` at 179 added to row S5); `dispatcher.luau` 534 to 544, 1224 to 1235 and 2366 to 2377; `dispatch.luau` 258 to 259. The design and test cells were right. The check passed again after that edit. Then `origin/main` moved and it fails: F1 below. The author commits `trace.md` with this review.
- `./zn lessons --check`: ok.

## The answers to review 001
- F1 (two slow-tier specs red): accepted. Both specs are edited as the Overrides entry says and are green. The cases moved to `--mode final` keep the one record line, its model and subject, no row on the dispatch branch, the measure buffer, the attempt's tokens, `quota`, and the partial review moved aside. The new refusal case fails for a refusal that comes late: it asserts the exit, the text, no state folder, no review file, no spend row, no record line and no CLI started. The log's "green as they are" sentence is replaced. One thing went with a removed case that was not about streams: F4 below.
- F2 (a promoted spec with no Overrides entry): accepted. The diff changes ten promoted specs and c0458's `Overrides:` line now names all ten; the entry for `d0416/nested-second-review.spec` says what changed and what it still pins.
- F3 (the trace check failed because main moved): accepted. The layer was restacked on cfb11d220, `Commit:` names 469c7d77d, and the check passed when this review started. The source cells were not read again after the fixes; I did that (above). Main has moved once more since: F1 below.
- F4 (three judges, two member lists): accepted. `lightgit.members` reads the raft document's `issues:` list, so `done` and `stop` count what the walk counts. With `lightgit.members` reading `store.members` again, the new case is red (`light-path.spec:1561`: `done` no longer refuses with the walk's text). The case covers the raft of three with a line naming the emergent ticket. The raft of one with a bare line has no case of its own; the same change would break it, so I raise nothing.
- F5 (zz-rules still described the removed modes): accepted. The three passages are corrected and the first is pinned in `models-skills.spec`. My sweep of the skills, `AGENTS.md` and `z-nile/README.md` for the removed modes, "stream review" and "a code review" finds only the two history notes in zz-rules and the README sentence that says there is no per-layer review.
- F6 (`./zn rounds <R>` defaulted to the code review): accepted. A raft's default kind is `final`, and the code kind's `file` step is worded as history. Both are pinned (`rounds-work-next.spec`, `rounds-dispatch.spec`). The second history line ("round N answered, history only") has no case; it is one line of text and I raise nothing.
- F7 (no case reached `validateMoves`' call of `raiseWhole`): accepted. With the call replaced by nil the new case is red (`light-publish.spec`, its first refusal: "expected false, got true"). The control publishes the whole raise and is accepted, so each refusal is the rule's.
- F8 (nothing acted on a light raft that outgrew the light rule): the code is accepted, the cases are not. See F2 below.
- F9 (the retired-table skip had no case): accepted. The case fails if the skip goes (the table would fail the parse) and if every unknown table were skipped (`[activities.nap]` must still fail).
- F10 (`./zn model final-review --for <R>` guessed only for a light raft): the code is accepted, and I saw it answer for R0159. Nothing pins it. See F3 below.
- F11 (the rollback named a commit that does not exist): accepted. `R0159.md` names the three hunks and the specs a revert of the cut alone turns red. The same edit records that R0159 itself was walked by the branch's engine, not `origin/main`'s as its Switch-over paragraph said: no per-layer review, one final review, at most 3 rounds. I accept that record: round 1 and this round applied every Code check to the whole diff.

## Findings

### F1 [high] `./zn trace R0159 --check` fails again: `origin/main` moved while this review ran
Where: `./zn trace R0159 --check`; the `Commit:` line of `trace.md`.
Evidence: the check passed twice during this review, on `origin/main` cfb11d220. At the end it prints `row Commit, commit: table is stale (R0159/1/c0458 is not stacked on the layer below)` and one `… did not run green for this stack` line for each of the table's 30 `check.sh` references, and nothing else: no empty cell, no unknown reference, no source file left out, and no line names a commit. `origin/main` is now 4c32695e5 ("tracker: prep c0466 Automate spend and preflight hooks (#832)"), one commit above cfb11d220: 20 files, all in c0466's folder.
Critique: this is one cause, as in review 001 F3: the layer is no longer on main's tip, and a reviewer cannot restack. The table has no other gap, and nobody erred. It is the second round in a row that a tracker-only commit on main ends a review of this raft with a red check.
Consequences: the restack gives a new finish commit, and `Commit:` must name it. F2, F3 and F4 change the layer too, so their fixes come before the restack. After it, every cell that cites a file the round changed needs its line read again, the source cells as well as the `c0458.md` ones: after round 1 only the document's cells were read, and nine source lines were off.
Recommendation: after F2, F3 and F4 are answered and the layer is finished again, `./zn restack R0159`, set `Commit:` to the new finish commit, read every cited line of each file the round changed, and run `./zn trace R0159 --check`.
Lesson: zz-review/not-stacked-is-main-moving
Erred: none
Upstream: none

### F2 [medium] The walk's half of the answer to F8 is pinned only by a pure case: three one-line mutants of the fix leave every spec green
Where: `z-nile/engine/workread.luau:479` and `:480` (`light = marked and lightWhy == nil`, `lightWhy = if marked then lightWhy else nil`); `z-nile/engine/dispatcher.luau:344` (`verdict.claimed and not verdict.light`); `z-nile/tests/tooling/light-path.spec.luau:541` to `:555` (the pure case) and `:849` to `:853` (the dry run; its comment says "here the walk is at trace"); `z-nile/engine/light.luau:25` and `:26` (the comment on `BOUND`).
Evidence: three mutants, each run on the copy.
- M1, `workread.luau:480` as `lightWhy = lightWhy` (the line as it stood before this fix). `./zn work next` then tells the final reviewer of every raft that was never marked light: "This raft was readied as light (./zn ready <issue> on an easy ticket) and is not light at its tip: its raft document does not say light: true. Judge whether its ticket is still easy, and raise it with a Level line if it is not." Nine of the ten specs that drive `work next` (all but the slow `approve-publish.spec`), `easy-path.spec` and the sequestered `walk.spec` stay green: 119 cases. To be sure the mutant changes the answer, I added one assertion to the copy's `rounds-work-next.spec` (the answer for R0020 does not contain "readied as light"): red with the mutant at line 320, green without it.
- M2, the same line as `lightWhy = nil`: the walk never tells a lapsed raft's reviewer anything. `light-path.spec`, `easy-path.spec` and `walk.spec` stay green: 54 cases.
- M3, `dispatcher.luau:344` without `verdict.claimed and`: the dispatched final prompt of every raft never marked light carries the same false sentence. `light-path.spec`, `models-dispatch.spec`, `trace-skeleton.spec`, `rounds-dispatch.spec`, `c0117/dispatch.spec`, `d0415/dispatch.spec` and `walk.spec` stay green: 86 cases. (The two slow specs that dispatch a final review do it for an issue id, which returns before that line.)
A search of every spec for the sentence finds three assertions. Two are in the pure case, which builds the `RaftFact` by hand. The third is the dispatcher's dry run on the grown raft, which reads `lightgit.of` and never `workread`. No case asserts that a raft never marked light is told nothing, at either command.
Critique: review 001 asked for the reason "in `work next`'s final-review answer and in the dispatcher's dry run". The answer pinned the dry run for one raft and the walk in a pure case. `work next` is how a worker in a session gets the brief, so the half that is not pinned at the reads is the one most reviewers will read. M1 is a one-line slip back to the old line, and its effect is a false statement in every raft's review brief, with an instruction to judge a raise. The tempting fix is one more pure case.
Consequences: the grown raft's fixture stops at `trace`, so a case that asks the walk has to commit a `trace.md` in the raft's folder on the layer and push it before `work next` answers `final-review`; that changes what the same case's later `./zn done` calls meet, so it may be simpler as a case beside it. The "told nothing" assertions need a raft never marked light that is at its final review at both commands: `light-path.spec`'s raft of three (its first c0458 case) is one, and `rounds-work-next.spec`'s R0020 is another for the walk. `light.luau`'s comment on `BOUND` says a raft that is no longer light "changes nothing in the walk: the bound only says what `light` reports"; this fix made that untrue.
Recommendation: three additions in `light-path.spec` and one comment. For the grown raft, in its case or one beside it: commit the trace skeleton and assert that `work next`'s final-review answer has "was readied as light" and "over the bound of 150". For a raft never marked light at its final review: assert that `work next`'s answer has no "readied as light", and that `./zn dispatch zz-review <R> --mode final --dry-run` has none either. Run M1, M2 and M3 against the new cases and record that each is red. Correct `light.luau`'s `BOUND` comment to say the reason reaches the final review.
Lesson: zz-execute/a-pure-case-does-not-prove-the-command
Erred: zz-execute
Upstream: none

### F3 [low] Nothing pins the answer to F10: with the old condition back, every spec is green
Where: `z-nile/engine/modelcmd.luau:283` (the condition) and `:267` to `:269` (the comment above it); `z-nile/tests/tooling/light-path.spec.luau:883` and `:891`.
Evidence: mutant M4 puts the old condition back (the guess only for a raft whose document says `light: true`). `light-path.spec` (26), `model-cmd.spec` (20) and `models-review-table.spec` (12) stay green. The two N4 assertions run on a raft marked light, where the old and the new code both guess. They look for "the builder's model is a guess" and "the builder's model could not be read", and the old sentences held both strings ("…the only review of the code, and the builder's model is a guess (…", "…took the light path, but the builder's model could not be read"), so they also pass with the old words. Review 001 asked for the two N4 cases to change; the answer left them as they were. The comment at `:267` still says "A marked light raft's final review is the only review of the code".
Critique: the fix is right and I saw it work on R0159. A later edit of that condition has no red to stop it. The tempting fix is to change the two strings only.
Consequences: none for the code. The case needs a raft that is not marked light and has no build spend row with a model, as the light raft of the N4 case has none.
Recommendation: one case on a raft never marked light with no build row: `./zn model final-review --for <R> --cli claude` prints no `same-model` on stdout and "the builder's model is a guess" on stderr. On the light raft, add that stderr does not say "took the light path". Run M4 and record it red. Reword the comment at `:267` for every raft.
Lesson: zz-test/a-test-must-fail-with-the-feature-deleted
Erred: zz-test
Upstream: none

### F4 [low] The stream case that was removed held pins that were not about streams, and the final-mode case did not take them
Where: `z-nile/tests/acceptance/c0117/dispatch-cli.spec.luau:370` to `:391` (the case "a design or final reviewer that writes nothing fails the step"); the removed case "a stream reviewer that writes no review fails the step, and its spend line is still printed" (in `git diff a1bd16f13 7a954f330`).
Evidence: for a reviewer that writes nothing and whose spend goes to a record line, the removed case asserted the state's outcome `failed` and its detail "the reviewer wrote no review", `--model` on the record line, no `--tokens` on it, and the attempt history (0 tokens for the last entry, 123 for the one before). The final-mode half of the case that remains asserts the exit, no review file, one record line and its subject. I added the seven missing assertions to that half on the copy and ran the spec: 24/24. So they hold for a final review, and no case says so.
Critique: these are the final review's rules now, and this spec is their only place at the command. The loss follows review 001's own words: its Recommendation said "the stream-only cases go" without saying that a stream case's other assertions move first, and the author did what it said.
Consequences: none; the assertions pass as written.
Recommendation: add to the final-mode half of that case: `state("c0010").outcome` is `failed` and its detail has "the reviewer wrote no review"; the record line has `--model` and no `--tokens`; the history's last entry has 0 tokens and the one before it 123.
Erred: zz-review
Upstream: none

A candidate lesson for zz-review, from F4 (the lead writes it if it agrees): when a Recommendation removes a case, it names the assertions of that case that are not about the removed thing and says which case takes them. Why: review 001 F1 said "the stream-only cases go", and the pins of the failure path went with them. Check: for each case this Recommendation deletes, which of its assertions still describe a rule that stays, and which case takes them?

## Code checks
Each check was applied to the lines the round changed (`git diff a1bd16f13 7a954f330`); round 1 judged the rest.
- Correctness: the affected gate and `./zn check c0458` are green, and the slow specs I ran are as recorded. `lightgit.members` gives a listed id that has no folder an empty document and so the default level, as `workread` does. `dispatcher.lapsedFinal` answers nil for any step but a raft's final review, and reads through the `lightgit.of` call that `origin/main`'s dispatcher made at the same place. `roundscmd.line` changes only the code kind's `file` step.
- Sequestration: passes; the one line is the generated `acceptance/watch.txt`.
- Weak tests: F2, F3 and F4. The cases for F4, F7 and F9 of review 001 each fail on the mutant they are for.
- Design adherence: the four additions to the Design (the member list, the default kind, the lapsed note, the guess for every raft) are recorded in the Verification log with their reasons. None drops an outcome.
- Architecture rules: `work.lapsedNote` is pure; the reads are in `workread`, `lightgit` and the dispatcher. `modelcmd` loses its require of `lightgit`; the dispatcher's require of it is the one `origin/main` has. No new edge.
- Performance: one `git diff --numstat` per dispatched final review of a raft marked light, which `origin/main` also ran. Nothing per walk is added.
- Judged criteria: none.
- Repository safety: the new cases build their repositories with the existing fixtures under `.cache` and commit as `@example.invalid`; no fence, hook, jail or `check.sh` command changed.
- Everything in the first round: round 1 did; this round found F2 to F4 in the fixes, and F1 is main moving.
- Lessons: F1, F2 and F3 each repeat an existing lesson. The one lesson the author added (`zz-execute/run-the-selected-slow-tier-before-the-review`) is one a different raft could fail, and its `when: both` fits an entry whose upstream is a design step.
- ruling line: the fixes add no `shipped:` key and no `Ruled (user, …), shipped: no` line.
- Bounded commands: the fixes start no process that nothing stops. My probes ran through `./zn run`.
- Overrides: all ten changed promoted specs are named on c0458's `Overrides:` line, and each keeps what it pinned for the modes that remain.

## Designs nobody reviewed
None: c0458 is the raft's one ticket and has a passing design review at risky. No ticket is raised.

## Judged criteria (final mode)
None: c0458 lists no Judged criterion.

Verdict: changes
