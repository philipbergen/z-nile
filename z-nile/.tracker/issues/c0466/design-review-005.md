# Review 005: c0466 (design mode)
Inputs: 0ea2b6cec (prep-automate-spend-and-preflight-hooks): `git diff 9556fda26 0ea2b6cec` over `z-nile/.tracker/issues/c0466/{c0466.md,guesses.md,harvest.md,acceptance/autospend.spec.luau,experiments/autospend.prototype.luau}`, `design-review-004.md`, `design-refute-004.md`, `z-nile/engine/buffer.luau:180-245`, `./zn rounds c0466 --kind design` ("round 5 of at most 5": this is the settling round).

What I ran, all through `./zn run --time 60`, in a scratch copy under `.cache/c0466-r5-review-39409`:
- The spec on the prototype. 20 cases pass. The two `buffer.fold` cases fail on an assertion, as recorded.
- A 3-line patch to `buffer.fold`: `mark` and `piece` lines go to `kept` before the `AGE_MS` test. With it, all 22 cases pass. So the fold row's `run` holds for an intended implementation too, which the record does not say (F3).
- Five mutants of this round's code. Each fails on an assertion:
  - `unrowed` keys by the bare name;
  - `unrowed` accepts the bare or the prefixed key;
  - `replaceMark` keeps the old marks;
  - `replaceMark` drops every item's marks;
  - `replaceMark` never inserts the new mark.

Round 5 checks the answers to review 004.
- Accepted as fixed: review-004 F2. `unrowed(files, rows, filed, raftId?)` keys through `autospend.key`, and the new raft case kills both the bare-key mutant and the tempting "either key" fix.
- Accepted as fixed: review-004 F4. "No status input", `replaceMark` and its case are in place. One leftover sentence is in F3 below.
- review-004 F3 is mostly fixed: the Rules rows, E4 and the Test plan were rewritten. What is left is in F3 below.
- review-004 F1 is accepted for its truthfulness half: G5 and the Rules row no longer claim what nothing checks. Its main recommendation, a sequestered filing-record case proven on a prototype patch, was declined even though the refute says "fixed". That makes it a refutation, and it is re-raised as F1 at the round maximum. It goes to the human.

### F1 [high] review-004 F1 re-raised (refuted in substance): AC6 still passes for the wrong implementations the issue now lists, and the sequestered filing-record case was not added
Where: c0466.md, Revision after design-review-004, "Caller rules, stated truthfully (F1)"; guesses.md G5; Rules row "a filed review is on the trail"; AC6
Evidence:
- The refute answers `fixed`, but the change is a statement, not a check. The issue now says itself that these pass AC1 to AC6:
  - `print(autospend.filedLine(...))` with a comment naming `filed.log`;
  - a `filed.log` in a step's own folder;
  - `status prepared` never calling `unrowed` or `prepTotal`;
  - a call in a dead branch.
- AC6 is a Checked criterion ("the pure rules are called where the Design says: … and the dispatcher"). By the severity rule, a Checked criterion that a wrong implementation can pass is high.
- G5's new reason is "the d0415 fixtures that file a review through the dispatcher need the implementation to prototype against". Review 004 showed that the prototype is one append beside `dispatcher.luau:1537`, and that the harness already drives both layouts (`d0415/dispatch.spec.luau:229`, `:341`–`:356`). The refute gives no new reason against that.
- What the author did do meets the lesson's escape clause: every unrun case is named to the human before approval (G5, "owner rules whether to accept this gap").
- The item is at its design maximum, so no further round can close this.
Critique: this filing path was wrong in rounds 2 and 3. Its only guard is now the executor's red-first fixture plus code review. The design cannot be sent back for another round without the owner.
Consequences:
- Option (a), accept: the executor's `tests/tooling/autospend-cli.spec.luau` becomes the only real check, and it is not sequestered. The executor can weaken it, and code review must hold it to the listed cases.
- Option (b), require the case: the prep goes past its maximum, which only the owner can allow. It needs a prototype patch of the dispatcher append and an `acceptance/filed.spec.luau` on d0415's harness, with its three mutants run.
Recommendation: escalate to the user:
- (a) Accept G5 as worded, and add to the Executor's fixture list that `filed.log` exists only under `{main}/.cache/dispatch/<item id>/`, never in the nested step folder. Cost: AC6 stays passable by the listed wrong implementations until code review.
- (b) Allow one more design round for a sequestered `acceptance/filed.spec.luau` run under AC6, covering stand-alone and nested `./zn dispatch zz-review` on d0415's harness and proven on `experiments/prototype.patch` with the mutants print-only, `stateDir` and wrong id. Cost: one extra round, about the dispatcher append plus one fixture spec.
- Either way, the owner's ruling goes on this bullet in `## Open to the human`.
Lesson: z-design/prove-specs-pass-on-a-prototype
Erred: z-design
Upstream: none

### F2 [medium] New in the G5 list: it leaves out wrong implementations that pass every check, including the raft double count review-004 F2 fixed only in the pure function
Where: c0466.md, Revision after design-review-004, "Caller rules, stated truthfully (F1)" ("Wrong implementations that pass AC1 to AC6: …"); guesses.md G5 ("the wrong implementations that still pass AC1 to AC6 are listed in the issue"); Executor's fixture list, the two-member raft case
Evidence: G5 tells the owner that the list is the gap they rule on, but the list has four entries. These also pass AC1 to AC6:
- `status <R-id> prepared` calls `autospend.unrowed(files, rows, filed)` with no raft id. Review-004 F2's double row then comes back at the caller: the raft review row `design-answer` wrote (`R0158 design-review-001`) does not cover the bare key, and a second row is written. The pure raft case cannot see this. The Executor's fixture case "a two-member raft through `raft-review`, `design-answer` and `status <R-id> prepared` gives prefixed review and refute rows" does not say exactly one review row per member, so it passes too.
- `model design-answer --for <R-id>` writes the subject without `autospend.raftSubject`, as a bare `design-review-001`.
- The dispatcher appends to `<main>/.cache/dispatch/<wrong id>/filed.log`, for example the raft id for a member's review. This is review-004 F1's third mutant.
- `finish` calls `preflight.run` after the affected specs, not before. Only a needle checks the order.
- `land` writes no `capture` row; the `land` needle alone does not show it.
Critique: the owner rules on a smaller gap than the real one, and the raft entry is the very defect the issue exists to prevent, on z-work's main path. The tempting fix is to add these five to the sentence. That still leaves a list nobody can check for completeness.
Consequences: none beyond the edits. The list becomes one entry for each `reasoned` row, which the Rules table already gives.
Recommendation:
- Rewrite the list as one bullet for each `reasoned` Rules row (`preflight order`, `affected leaves out green guards`, `a filed review is on the trail`, `calls are wired`). Each bullet gives its surviving mutants, the five above included.
- In the Executor's fixture list, make the raft case assert exactly one `R0158 design-review-NNN` row per member after `status <R-id> prepared`, and add the wrong-id `filed.log` case.
- Point G5 at that list.
Lesson: z-design/spec-design-correspondence
Erred: z-design
Upstream: none

### F3 [low] The lines rewritten this round still contradict each other and the new revision
Where: c0466.md line 82 ("Prototype (F3)"), line 132 (E4), line 83 ("No silent loss (F5)"), Rules and mutants table, guesses.md G5
Evidence:
- Line 82 was edited this round but still ends "(guess G5, reworded: the fixture harness for dispatcher filing is d0415's and is large)". G5's new Why gives a different reason.
- Line 82 says "Seventeen mutants". It lists fifteen, counting the two `covered` variants. E4 says "Ten mutants … in rounds 3 and 4".
- Line 82 says "passes 18 cases". The spec now has 22 cases, and 20 of them pass on the prototype.
- Line 83 still says `mark` and `piece` are exempt "while their item is not prepared (bounded by the item's maximum rounds)". It is not marked superseded by the new F4 bullet's "with no status input", which is the very sentence review-004 F4 named.
- The Rules table has no row for `unrowed` keying by the raft id (review-004 F2 asked for one) or for `replaceMark`, although both mutants ran.
- "`status <id> prepared` drops the item's pieces when it folds them" has no row and no case.
- The fold row is marked `run`, but no record shows the case passing for a fixed `buffer.fold`. It does pass, with the 3-line patch in Inputs.
Critique: the executor and the owner read several answers to "what ran" and "which reason".
Consequences: none beyond the edits.
Recommendation:
- Drop the old reason from line 82.
- Correct the mutant and case counts, and make E4 agree.
- Mark line 83 "(superseded by Revision after design-review-004, F4)".
- Add Rules rows `unrowed keys by raft | autospend :: on a raft … | bare key | run` and `a new mark replaces the item's older | autospend :: writing a mark | keeps old marks | run`.
- Add a pure case, or a fixture entry, for pieces dropped at `prepared`.
- Record the `buffer.fold` patch result in E4.
Lesson: z-design/restated-rules-move-together
Erred: z-design
Upstream: none

Verdict: changes
