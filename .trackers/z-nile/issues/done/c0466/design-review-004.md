# Review 004: c0466 (design mode)
Inputs: 9556fda26 (prep-automate-spend-and-preflight-hooks): `git diff 50e871503 9556fda26` over `z-nile/.tracker/issues/c0466/{c0466.md,guesses.md,harvest.md,acceptance/*,experiments/autospend.prototype.luau}`, `design-review-003.md`, `design-refute-003.md`, `z-nile/engine/{dispatcher,buffer}.luau`, `z-nile/tests/acceptance/d0415/dispatch.spec.luau`. I ran `acceptance/autospend.spec.luau` on the prototype in a scratch copy under `.cache/c0466-r4-review-*` (`./zn run --time 120`). The result matches the record: 18 cases pass, and the two `buffer.fold` cases fail on an assertion. I also spot-ran 10 mutants. Every one failed on an assertion: key ignores the raft id, `raftSubject` always prefixes, `dispatchFiled` always false, `shareRaft` measure on every member, `prepCount` zero, `dispatchedPrep` drops lines, `lastMark` ignores the id, `closesAs` never `prep`, and `parseTotals` without unescaping.

Round 4 checks the answers to review 003.
- Accepted as fixed: review-003 F2 (the filed text now feeds `unrowed`, and the highest unrowed review takes the span, guess G6) and F5 (mark and piece are kept past `AGE_MS`; see F4 below for a gap in how).
- review-003 F1 is accepted for the path: one fixed `<main>/.cache/dispatch/<id>/filed.log`, outside any step's `st.dir`. Its check half is re-raised under F1 below.
- Re-raised: review-003 F3, as F1 below.
- review-003 F4 is not fully fixed: see F3.
- New: F2, a defect in the redefined `unrowed`.

### F1 [high] review-003 F3 (and F1's check) re-raised: the caller rules are still pinned only by needles, the refutation's reason does not hold, and G5 was not reworded as the refutation says
Where: c0466.md, Revision after design-review-003, "Prototype (F3)" and "Executor's fixture list"; acceptance/wiring.spec.luau "the dispatcher appends the filed-review line to the trail beside its print"; Rules and mutants row "a filed review is on the trail"; guesses.md G5
Evidence:
- The new wiring case asks for four things: `autospend.filedLine(` in `dispatcher.luau`; `filed.log` in `dispatcher.luau`; `filed.log` in `main.luau`; and the first `the review is` (today the print at `:1537`) less than 400 characters past the call. Two concrete wrong implementations pass all four:
  - `print(autospend.filedLine(l.dir, name))` with a `-- filed.log` comment ("print only").
  - `fs.writeFile(stateDir .. "/filed.log", …)`, which is review-003 F1's own defect moved to a new file name. `stateDir` is the step's folder for a nested review.
- The Rules row still says the case kills "dispatcher only prints, or writes a step's own folder". It kills neither.
- The refutation keeps the caller cases out of `acceptance/` because "the fixture harness for dispatcher filing is d0415's and is large". That harness already exists and already drives both layouts this fix names:
  - stand-alone `./zn dispatch zz-review c0010 --mode …` at `d0415/dispatch.spec.luau:229`;
  - nested, an author's run whose review state is `{parent}/zz-review-raft-R0091-1`, at `:341`–`:356`, with fake CLIs (`fakecli.mode(h, "claude.zz-review", "script")`).

  A case asserting `{h.f.main}/.cache/dispatch/<id>/filed.log` after each run reuses it. The dispatcher's change is one append next to `:1537`, so prototyping it is a few lines, not "the implementation". The lesson asks that no case be left unrun because its fixture is slow or awkward to build.
- The refutation says "G5 is reworded with that reason". `guesses.md` G5 is unchanged: "prep built no prototype, so mutant rows stay reasoned Why: a fixture specs cannot be proven to fail on an assertion without the code". That is now false, and it is the line the owner would rule on at approval.

Critique: the dispatcher filing path has now been wrong in two rounds running (`st.dir` trail, then needles that accept `st.dir`). This is exactly the rule whose only check is a needle. The tempting patch is a stricter needle, for example `dispatcher.home(ctx)` within N characters of `filed.log`. A needle still passes for dead code and for a wrong id.
Consequences:
- A sequestered caller case needs a prototype patch of the dispatcher append. Keep it as `experiments/prototype.patch` beside the pure prototype, run against d0415's helpers.
- Its mutants (print only, `stateDir`, wrong id) must be run and recorded.
- AC6's label then covers a real run, not only text.
Recommendation:
- Add a sequestered case to `acceptance/` (say `filed.spec.luau`, run under AC6). It drives d0415's fixture through a stand-alone and a nested `./zn dispatch zz-review` and expects `filed.log` under `{main}/.cache/dispatch/<item id>/` to hold `autospend.filedLine(…)` for the filed review, and no `filed.log` in the nested step folder.
- Run it on a prototype patch of the dispatcher append, with the three mutants above. Record the outcome and mark that row `run`.
- For the remaining caller rows (`status prepared` calling `unrowed`/`prepTotal`, `model design-answer`, `land`, `finish`), either add the same kind of case, or reword G5 truthfully. A truthful G5 names each unrun row, the needle mutants that survive it (for example "`status prepared` never calls `unrowed`" passes AC6), and the reason, so the owner rules on what is really unchecked.
- Fix the Rules row so it claims only what its case kills.
Lesson: z-design/prove-specs-pass-on-a-prototype
Erred: z-design
Upstream: none

### F2 [high] New in the redefined `unrowed`: it has no raft key, so `status <R-id> prepared` writes a second review row for an interactive raft review that `design-answer` already recorded
Where: c0466.md, Revision after design-review-003, "`unrowed` takes the filed text (F2)"; Revision after design-review-002, "Raft answers (F4)" ("`status <R-id> prepared` … for a settling review with no answer, the review row"); experiments/autospend.prototype.luau `autospend.unrowed`
Evidence:
- `unrowed(files, rows, filed)` checks `autospend.covered(rows, "design-review", name)` with the bare name `design-review-001`.
- On a raft, `model design-answer --for R0158` writes the members' rows as `R0158 design-review-001` (`raftSubject`, `shareRaft`).
- `covered` matches a subject equal to the key or starting with `key .. " "`. `"R0158 design-review-001"` is neither, so `unrowed` returns `design-review-001` as unrowed.
- `status R0158 prepared` then writes `R0158 design-review-001` a second time over the span from the last mark. That is the double count this issue exists to prevent, on the raft path.
- A dispatched raft review is skipped by `filed.log`, so only the interactive path doubles. That is z-work's primary path.
- No case passes a raft id to `unrowed`.

Critique: the signature was changed this round to add `filed`, and the raft caller it also serves was not carried through. The tempting fix is to make `covered` match the key anywhere in the subject. That would make `design-review-001` match a member's own row for a raft round, the very collision the raft prefix exists to stop.
Consequences: `unrowed` must build its key with `autospend.key(name, raftId)`. On a raft its rows are the members' rows (all of them, since the measure sits on the lowest id but every member carries the subject).
Recommendation:
- Make it `autospend.unrowed(files, rows, filed, raftId?)`, keying with `autospend.key(name, raftId)`.
- Add pure cases: with `raftId = "R0158"`, a member row `R0158 design-review-001` covers `design-review-001`; a member's own `design-review-001 x` row does not cover the raft's round.
- Add a Rules row (mutant "unrowed keys by the bare name") and run it on the prototype.
Erred: z-design
Upstream: zz-review

### F3 [medium] review-003 F4 only half fixed: replaced statements still stand in the Rules table, E4, the Test plan and G5, and the prototype record contradicts the table
Where: c0466.md line 127 (E4), line 138 (Test plan), line 154 (Rules row), lines 148–162 (`reasoned` rows of pure functions), line 82; guesses.md G5
Evidence:
- Line 154 still names `autospend :: keepsMarkOnFold`, which review-003 F4's evidence named as gone from the spec. The case is the `buffer.fold` one, already listed at line 162, so the table holds the rule twice.
- Line 127 (E4) still says "Not run (no prototype): rows below are `reasoned`". A prototype now exists.
- Line 138 (Test plan) lists the old three executor cases. Line 84 lists twelve.
- Line 82 says "The Rules rows of the pure functions are `run`". Yet these pure-function rows are still `reasoned`:
  - `lastMark nil`;
  - `prepTotal, closesAs`;
  - `shareRaft`;
  - `prepCount`;
  - `dispatchedPrep`;
  - `renderTotals/parseTotals`.

  I ran the mutants of `shareRaft`, `prepCount`, `dispatchedPrep`, `lastMark`, `closesAs` and `parseTotals` on the prototype, and each fails on an assertion, so they could be recorded as run.
- Line 82 says "Eight mutants" and lists seven.
- G5 is stale (F1).

Critique: the executor reads two answers to "what is run" and "which cases do I add". It may skip the twelve-case list because the Test plan names three.
Consequences: none beyond the edits.
Recommendation:
- Delete row 154.
- Rewrite E4 and the Test plan to match lines 82 and 84.
- Run the remaining pure rows' mutants on the prototype, record them, and mark them `run`.
- Correct the mutant count.
- Reword G5 (F1).
Lesson: z-design/spec-design-correspondence
Erred: z-design
Upstream: none

### F4 [low] review-003 F5's fix says "while their item is not prepared", but `buffer.fold` has no input that says so, and nothing removes old marks
Where: c0466.md, Revision after design-review-003, "No silent loss (F5)"; `buffer.luau:188`–`:241`; acceptance/autospend.spec.luau "a mark and a piece older than the age limit survive a fold while their item is not prepared"
Evidence:
- `buffer.fold(lines, ids, branch, head, nowMs, takeBegins)` knows no item's status.
- The aged case passes for "mark and piece never age". So the executor must choose between that and adding a status input. The design names neither.
- "Bounded by the item's maximum rounds" holds for pieces, which `status prepared` consumes. It does not hold for marks: every automatic row writes a new mark, and no line says the older ones are dropped. The worktree's `.cache/measure.tsv` gains one never-aging line per trigger for the checkout's life.
Critique: a small gap, but the executor has to make a decision the design left open.
Consequences: none beyond the edit.
Recommendation: state the mechanism. `mark` and `piece` lines are exempt from `AGE_MS` in `buffer.fold`, with no status input. Writing a mark drops the item's older marks. `status <id> prepared` drops the item's pieces when it folds them. Add a pure case where a second mark replaces the first.
Erred: z-design
Upstream: none

Verdict: changes
