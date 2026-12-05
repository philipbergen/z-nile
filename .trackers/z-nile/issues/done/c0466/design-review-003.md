# Review 003: c0466 (design mode)
Inputs: 50e871503 (prep-automate-spend-and-preflight-hooks): `git diff fc894ddbb 50e871503` over `z-nile/.tracker/issues/c0466/{c0466.md,guesses.md,acceptance/*}`, `design-review-002.md`, `design-refute-002.md`, `z-nile/engine/{dispatcher,buffer}.luau`, `z-nile/skills/{zz-rules,z-raft}/SKILL.md`, `<main>/.cache/dispatch/c0466/{state.json,trail.log,zz-review-design-c0466-*/state.json,trail.log}`.

Round 3 checks the answers to review 002.
- Accepted as fixed: review-002 F3 (G4, `dispatchedPrep`), F4 (the z-raft §4 call and its needle, the dropped "next raft-review" trigger), F6 (I confirmed all four zz-rules needles are present today at `:136`, `:137`, `:138` and `:141`, so the case is red before the edit), F7 (the totals encoding and the missing-file rule) and F8.
- Re-raised: review-002 F1, because the filed line goes to a folder the reader never reads. Also review-002 F5, because I do not accept the refutation's reason.
- New: F2 is a defect in review-002 F2's fix. F4 and F5 come from the same fix.

### F1 [high] review-002 F1 still not fixed: a dispatched review's state folder is `<id>/zz-review-…-N/`, so the filed line never reaches `<id>/trail.log`, and the wiring check does not kill "print only"
Where: c0466.md, Revision after design-review-002, "The filing record (F1)"; acceptance/wiring.spec.luau "the dispatcher appends the filed-review line to the trail beside its print"
Evidence:
- The fix appends the line to `{stateDir}/trail.log`, with `stateDir = st.dir` (`dispatcher.luau:1117`). For a review step, `st.dir` is the step's own folder. `<main>/.cache/dispatch/c0466/zz-review-design-c0466-1/state.json` has `"dir": ".../dispatch/c0466/zz-review-design-c0466-1"`. That folder holds its own `trail.log`, and the model-pick note written at `:1266` sits there, not in `c0466/trail.log`. The reader reads `<main>/.cache/dispatch/<id>/trail.log`. So `dispatchFiled` is false on every review dispatched inside a chain, this prep's three reviews included, and the double count stays.
- The wiring case asks for three things: `autospend.filedLine(` somewhere in `dispatcher.luau`, `trail.log` somewhere in it, and the first `the review is` less than 400 characters past that call. `trail.log` is already in the file at `:1266`, `:1402` and `:2422`. So `print(autospend.filedLine(l.dir, name))` in place of today's print passes all three. That is exactly the "print only" mutant the Rules row says the case kills.
- The pure `dispatchFiled` case builds its trail with `filedLine`, so it cannot see where the line goes.

Critique: the fix trusts that `stateDir` is the item's folder. Round 2's Recommendation wrote the same `{stateDir}/trail.log` next to `<main>/.cache/dispatch/<id>/` as if they were one place. The tempting patch is to make the reader glob `<id>/*/trail.log`. That couples the reader to the dispatcher's step-folder naming, and a stand-alone `./zn dispatch zz-review` may use a different layout.
Consequences: the writer and the reader need one fixed path that does not depend on how the step was started. That path's lifetime must run until `status <id> prepared`. The check must read what the dispatcher writes, not grep the dispatcher's source.
Recommendation:
- Have the dispatcher append the line to one fixed file per item, for example `{dispatcher.home(ctx)}/{id}/filed.log` (the item's home, never `st.dir`). State that the dispatcher never removes it while the item is outside `done/`.
- Have the reader read only that file.
- Replace the wiring case with a sequestered real-dispatch case in a d0415-style fixture under `.cache/<unique>`. It runs the filing path for a nested review step and expects `dispatchFiled` on the file the reader reads to be true. Run it in both layouts: a review inside a chain, and a stand-alone `./zn dispatch zz-review`.
- Fix the Rules row: the mutant "print only" (and "writes `st.dir`") is killed by that case.
Lesson: z-design/results-land-on-every-path
Erred: z-design
Upstream: zz-review

### F2 [high] New in review-002 F2's fix: `unrowed` writes a second row for every dispatched review, and gives several unrowed reviews the same span
Where: c0466.md, Revision after design-review-002, "Pieces and the settling review (F2)"; acceptance/autospend.spec.luau "a settling review with no answer is written at prepared"
Evidence:
- `status <id> prepared` writes a `design-review-NNN` row "for every filed `design-review-NNN.md` with no row". `autospend.unrowed(files, rows)` takes no trail and is not gated by `dispatchFiled`.
- The dispatcher's review row is not in the prep branch. `publishMeasured` publishes it on origin/main while the item is in the backlog (`dispatcher.luau:618`). Otherwise it sits in `st.pending` (`:604`, `:615`). c0466's own `spend.d` on this branch has no `design-review-001` or `design-review-002` row, only the author's two typed `design-refute-NNN` rows.
- So at `status c0466 prepared`, `unrowed` returns `design-review-001`, `-002` and `-003`, all three filed by the dispatcher, and writes three more rows. That is the double count review-001 F1 closed, now one round later.
- Each of those rows is "the span from the last mark closed as that review". Three rows over one span count that span three times, and in this case none of the three is the author's.
- An interactive author who skipped `model design-answer` for round 1 hits the same stacking.

Critique: the settling-round row is right, but "no row in this branch" is the wrong test for "nobody recorded it". The tempting fix is to also skip names whose row exists on origin/main. That needs a fetch, and it misses rows still pending in the dispatcher's state.
Consequences: `unrowed` needs the trail (F1's fixed file) as an input. It also needs a rule for more than one unrowed name: one span can be one row only.
Recommendation:
- Make it `autospend.unrowed(files, rows, filed)`. It skips every name `dispatchFiled` reports, and returns at most the highest-numbered remaining review, which gets the span from the last mark. Any earlier unrowed, undispatched review gets no measure: either a row with `unmeasured = tokens,ai,wall,cpu` and a note, or nothing. Pick one and record it as a guess.
- Add pure cases: two filed names, both dispatched, give `{}`. Two undispatched unrowed names give only the higher one.
- Add a sequestered CLI case: a fixture whose trail names `design-review-001` and `-002` as filed gets no `design-review` row at `status prepared`.
- Add a Rules row: mutant "unrowed ignores the trail".
Erred: z-design
Upstream: none

### F3 [high] review-002 F5 re-raised: the refutation's reason does not hold, and every fix this round is checked through a pure stand-in, never through the caller
Where: c0466.md, Revision after design-review-002, "Checks (F5)" and "Fixtures"; guesses.md G5; Rules and mutants (rows `reasoned`)
Evidence:
- The refutation keeps the CLI fixtures out of `acceptance/` because "there is no prototype, so a fixture written here could not be proven to fail on an assertion". The cure for that is the prototype, and the lesson requires one. It asks that every sequestered case be run on `experiments/prototype.patch`, and that no case be "left unrun because its fixture is slow or awkward to build (a real-git case…)". The design has no `experiments/` folder.
- Every round-2 answer is pinned only by a pure function, with no caller case: `unrowed`, `dispatchedPrep`, `dispatchFiled`, `filedLine`, `renderTotals` and `delta`.
- The remaining callers are checked only by substring needles. `has(body(main, "status"), "autospend.row(")` passes for one call in a dead branch. So `status prepared` could skip `unrowed`, skip `dispatchedPrep` and fold no pieces, and AC1 to AC6 would still pass. F1 above shows a concrete mutant of this kind that survives.
- The executor's fixture list ("Fixtures", c0466.md line 69) was not updated in round 2. It does not hold review-002's requested cases:
  - the dispatcher filing then `model design-answer` writes no row;
  - a piece, then a typed spend, then `status prepared` gives one `prep` row;
  - a settling round 2 with no refute gets its row;
  - `ZN_DISPATCH=1` with a 6-line spec gives `added = 6` and no tokens;
  - the two-member raft through `raft-review`, `design-answer` and `status <R-id> prepared`.

  So an executor following the document will not write them.
- G5 turns "check.sh can be passed by a wrong implementation" into a guess. A guess does not close a high.

Critique: naming unrun mutants at approval is the lesson's last resort for a case that truly cannot run. Here every case can run once a prototype exists.
Consequences: a prototype of `autospend.luau`, the `buffer.fold` kind change, the dispatcher's filed line and the `status`/`model`/`finish` calls, kept as `experiments/prototype.patch`. The fixtures run real git under `.cache/<unique>` with their own origin and commit as `@example.invalid`, as `c0084/spend-command.spec.luau` does.
Recommendation:
- Build the prototype.
- Move the CLI cases into a sequestered `acceptance/autospend-cli.spec.luau`, run under AC1 to AC3 and AC6. Cover the cases listed above, plus F1's and F2's cases from this round.
- Run each listed mutant on the prototype and record its outcome in Unknowns & experiments. Mark those rows `run`.
- Withdraw G5. If a case still cannot run, name it under the issue's guesses with the reason it cannot run, not with "no prototype".
Lesson: z-design/prove-specs-pass-on-a-prototype
Erred: z-design
Upstream: none

### F4 [medium] Round-1 revision lines that round 2 replaced still stand and contradict it
Where: c0466.md, Revision after design-review-001, "Closing spans (F3)" (line 63), "Marks (F8)" (line 66) and "Fixtures" (line 69)
Evidence:
- Line 63 still says "`prep` pieces are buffer `row` lines (phase `prep`)". That is the defect review-002 F2 found. Line 73 says pieces are their own kind `piece`.
- Line 66 still names `autospend.keepsMarkOnFold` and `stageOfIgnoresMark`. The spec no longer has them; it uses the `buffer.fold` case.
- Line 69 still lists the old fixture set (see F3).

An executor reading top-down meets the wrong storage first. Nothing marks it as replaced.
Critique: two answers to one question invite the executor to build the one that was refuted.
Consequences: none beyond the edit.
Recommendation: strike or rewrite lines 63, 66 and 69 so that each says what round 2 decided, or mark each one "replaced by Revision after design-review-002, F…". Keep one statement per rule.
Lesson: z-design/spec-design-correspondence
Erred: z-design
Upstream: none

### F5 [medium] New in review-002 F2's fix: a `piece` older than `buffer.AGE_MS` is dropped silently, and the `prep` row shrinks with no `unmeasured` flag
Where: c0466.md, Revision after design-review-002, "Pieces and the settling review (F2)"; `buffer.luau:11` and `:235`
Evidence:
- `buffer.fold` keeps or takes a line only while `nowMs - line.ms <= buffer.AGE_MS` (14 days). Any older line, of any kind, is gone from both lists after the next fold.
- The design says "a lost mark gives `unmeasured`, never a guess" (line 66), but says nothing for a lost piece.
- A prep that pauses for more than 14 days after round 1 (a parked design, a design waiting on the owner's approval) loses round 1's piece at the next commit or spend. `status prepared` then writes a `prep` row without it, and nothing says so.
- The new `buffer.fold` case uses ages inside the window, so it cannot catch this.

Critique: the piece was added this round to keep the prep work, and a fold can still drop it without a word.
Consequences: either pieces are exempt from the age limit, which brings a new bound (an item that never reaches prepared keeps its pieces), or the loss is detected and flagged.
Recommendation: keep `mark` and `piece` lines past `AGE_MS` while their item is not prepared, since they are bounded by the item's maximum rounds. Alternatively, have `status prepared` flag `unmeasured` on the `prep` row when a filed round has neither a piece nor a row. Pick one. Add a `buffer.fold` case with a piece older than `AGE_MS` and a Rules row: mutant "the age limit drops pieces".
Erred: z-design
Upstream: none

Verdict: changes
