# Review 002: c0466 (design mode)
Inputs: fc894ddbb (prep-automate-spend-and-preflight-hooks): `z-nile/.tracker/issues/c0466/{c0466.md,check.sh,guesses.md,harvest.md,acceptance/*}`, `design-review-001.md`, `design-refute-001.md`, `git diff 81b5be832 fc894ddbb`, `z-nile/engine/{buffer,dispatcher,sessionread,main}.luau`, `z-nile/skills/{z-design,z-raft,z-idea,zz-rules}/SKILL.md`, `<main>/.cache/dispatch/*/trail.log`.

Round 2 checks the answers to review 001.
- Accepted as fixed: review-001 F5 (Overrides). I re-read `d0415/dispatch.spec.luau:190,192`, `c0117/docs.spec.luau:91,94` and `c0116/docs.spec.luau:33,48,61,206,207`. `buffer.luau` is a new touched module, and no promoted spec pins the `begin` fold that F8 changes.
- Also accepted: F8's line-kind design, F10 and F11.
- Re-raised: F1, F3, F4, F6, F7 and F9. Each fix either does not work against the code or is checked by a spec that cannot fail.
- New: F7 below, a defect in F2's fix. F8 is low.

### F1 [high] review-001 F1 not fixed: the dispatcher never writes the trail line `dispatchFiled` looks for
Where: c0466.md, Revision after design-review-001, "Dispatcher rows (F1)"; acceptance/autospend.spec.luau "a design-review the dispatcher filed (named in its trail)"
Evidence: `dispatch: the review is {l.dir}/{name}` is only a `print` to stdout (`dispatcher.luau:1537`). The dispatcher writes `trail.log` in two places only:
- the model-pick note (`:1271`);
- the adapter's per-line notes (`noteLine`, `:1404-1410`).

`grep -rn "the review is" <main>/.cache/dispatch/*/trail.log` finds no filing line in any dispatch folder. That includes c0466's own folder, where the dispatcher has already filed design-review-001. So `autospend.dispatchFiled(trail, "design-review-001")` is false on every real trail. The author's `./zn model design-answer` then writes a second `design-review-NNN` row for a round the dispatcher already recorded on `zn-dispatch`. That is the double count F1 described. The spec passes because it hands the function a trail string that the dispatcher never produces.
Critique: the fix moves the problem into a pure function and tests it against an imagined input. The tempting fix is to match some other trail text. No trail text names the filed file today.
Consequences: the reader needs a record the dispatcher writes when it files the review, and that record has to survive until the author's next trigger. For an interactive author it must also be readable from the prep worktree: `<main>/.cache/dispatch/<id>/`, with `<main>` resolved through `git rev-parse --git-common-dir`.
Recommendation: make the dispatcher append `dispatch: the review is <dir>/<name>` to `{stateDir}/trail.log` next to the print at `dispatcher.luau:1537`. `dispatcher.luau` is already a touched module. Say how the writer finds `<main>`. Add a sequestered case that files a review through the dispatcher's filing path in a d0415-style fixture, reads the trail the dispatcher wrote, and expects `dispatchFiled` to be true. Add a second case where `model design-answer` after that filing writes no row. Add a Rules-and-mutants row: mutant "print only", killed by that case.
Lesson: z-design/results-land-on-every-path
Erred: z-design
Upstream: none

### F2 [high] review-001 F3 not fixed: prep pieces kept as `row` lines are folded by the next commit or spend, and the settling review has no trigger
Where: c0466.md, Revision, "Closing spans (F3)"; Design, Triggers; Solution bullet 2
Evidence:
1. `buffer.fold` takes every line of the item that is not a `begin` (`buffer.luau:236`) and writes each `row` line as its own row (`:300`). Every caller does this: `./zn commit` (`recordAndCommit`, `main.luau:4965`), `./zn finish` (`:4401`) and the typed `./zn spend` that the Non-goals keep (`:7792`). This prep ran a typed `./zn spend c0466 --note design-refute-001` at 18:17, and that call folded the buffer's `test` lines (`spend.d/m5-max.local-d58232d2.tsv`). A round-1 `prep` piece left in the buffer then becomes a standalone `prep` row at the next fold. At `./zn status <id> prepared`, `covered(rows, "prep", "")` matches that row, because an empty key matches any row of the phase. So the folded `prep` row is skipped and the tail after the last round is never written.
2. In the settling round (an approving review, or one with only low findings), the author answers nothing. z-design step 3 runs `./zn model design-answer` only "to answer every finding". So no trigger writes that round's `design-review-NNN` row. Its span runs from the last `model design-review` to `status prepared`, and it lands in the `prep` tail. Every design therefore loses its last review row and bills that review to prep. The fix's claim, "the prep row holds only the work outside review rounds", is false for every design.
Critique: the fix adds a buffered state that the buffer's existing consumers destroy. The tempting patch is "fold keeps `row` lines of phase `prep`". That breaks the dispatcher's own `row` lines, which have phase `prep` too (state.json `pending`, `dispatch z-design`).
Consequences: prep pieces need a kind that no fold consumes, like the new `mark`. The settling review needs a close point the author always reaches.
Recommendation:
- Store prep pieces as their own buffer kind (`piece`, phase `prep`). `fold` keeps that kind, as it keeps `mark`, and only `status <id> prepared` consumes it.
- Have `status <id> prepared` first write a row for any filed `design-review-NNN.md` that has no row: the span from the last mark to the prepared call, closed as that review. Only after that does it fold the pieces and tail into `prep`. Alternatively name another trigger that every settling round passes, for example `./zn rounds <id>` reporting `settled`.
- Add sequestered CLI cases in a fixture: a piece followed by a typed `./zn spend` and then `status prepared` gives one `prep` row holding piece plus tail. A design whose round 2 approves with no refute gets a `design-review-002` row. Add Rules-and-mutants rows for both.
Erred: z-design
Upstream: none

### F3 [high] review-001 F7 not fixed on the dispatch path: G3 drops the prep line counts for every dispatched prep
Where: c0466.md, Revision, "Dispatcher rows (F1)" and "Prep line counts (F7)"; guess G3
Evidence: G3 stops the automatic `prep` row when `ZN_DISPATCH=1`, on the grounds that the dispatcher's step row holds the session. But the dispatcher's pending rows are buffer `row` lines, and `rowFrom` sets `added = 0, removed = 0` (`buffer.luau:164-170`). No dispatcher path calls `spend.prepStats`: its only caller is `main.luau:7578-7581`. Before c0466, a dispatched z-design typed `./zn spend <id> --phase prep`, which counted the lines. After c0466 the skills drop that call, and G3 suppresses the automatic one. So every dispatched prep, this one included, records zero lines for its `check.sh`, `acceptance` and `experiments`. That is the loss F7 named, now on the main path.
Critique: F1's token fix and F7's line fix conflict, and the design kept only F1's.
Consequences: the line counts and the session measure have to come from different writers under dispatch, without double-counting tokens.
Recommendation: under `ZN_DISPATCH=1`, `status <id> prepared` still writes the `prep` row's line counts (`autospend.prepCount`). It leaves the `tokens`, `ai`, `wall` and `cpu` cells empty and gives the row a note saying the dispatcher's step row holds the measure (for example `prep lines; measure in dispatch row`), and the skip rule treats that note like any reading note. Alternatively have the dispatcher's `prep` step row take `prepCount` of the worktree. Pick one and record it in G3. Add a case: with `ZN_DISPATCH=1` and an uncommitted 6-line acceptance spec, there is one `prep` row with `added = 6` and no tokens. Add a mutant row: "G3 suppresses the lines too".
Erred: z-design
Upstream: none

### F4 [high] review-001 F4 not fixed: z-raft never runs `model design-answer`, and a raft record gets one review, so no "next raft-review" comes
Where: c0466.md, Revision, "Raft triggers (F4)"; Design, "Skills and docs changed"
Evidence: the fix's raft review row comes from `./zn model design-answer --for <R-id>`. z-raft §4 (`z-raft/SKILL.md:42`) tells the author to "Answer every finding once, in the raft document or in `design-refute-NNN.md`" and never names `./zn model design-answer`. The Design's skill edits only remove z-raft:44's spend lines; they add no such call. The fix also says "the next `raft-review` … writes `<R-id> design-refute-NNN`". But z-raft allows "One challenge of this record … There is no second reviewer", so that trigger never fires. In an interactive raft with a subagent reviewer, no command writes `<R-id> design-review-NNN`. `status <R-id> prepared` then writes a single `design-refute-NNN` row that holds both the review and the answer. The captured Problem names this point: "a returned subagent review (… z-design and z-raft)".
Critique: the trigger exists, but nothing in the documented flow reaches it.
Consequences: z-raft gains a model call. If that is not wanted, `status <R-id> prepared` must split the span without a mark at the moment the review is filed.
Recommendation: add to z-raft §4 "answer on the model `./zn model design-answer --for <R-id>` prints". The command already answers for an R-id: `./zn model design-answer --for R0100` exits 0. List z-raft §4 in "Skills and docs changed" and add a positive docs needle for it. Drop the "next raft-review" trigger, or state that it applies only to a refold's new record. Add a CLI case: a fixture raft of two members, `model raft-review`, then `model design-answer`, then `status <R-id> prepared`, gives one prefixed review row and one prefixed refute row on each member, with the measure on the lowest id.
Erred: z-design
Upstream: none

### F5 [high] review-001 F6 not fixed: the sequestered checks still pass with the behaviour wrong
Where: acceptance/autospend.spec.luau (new cases), acceptance/wiring.spec.luau, check.sh AC1 to AC3 and AC6, Rules and mutants (the new rows and `calls are wired | … | run`)
Evidence:
- The new cases test pure stand-ins, not the code where the listed mutants live. `autospend.keepsMarkOnFold(lines, id)` and `autospend.stageOfIgnoresMark` can return constants. The mutant "fold deletes the mark" is a change to `buffer.fold` (`buffer.luau:236`), and no case calls `buffer.fold`.
- `dispatchFiled` passes on a trail the dispatcher never writes (F1).
- `prepCount` passes while the writer never calls it.
- The wiring needles are bare substrings. `has(body(main, "land"), "autospend")` passes on a comment or an unused `local autospend = require(...)`, and so does `has(read("modelcmd.luau"), "autospend")`.
- The CLI fixtures that would kill the wiring mutants were moved to an executor-written `tests/tooling/autospend-cli.spec.luau`, outside check.sh.
- The wiring row is marked `run` because "check.sh fails now". That run tested no mutant. It only shows the code is absent.

So a writer that uses `sessionread.running`, never writes marks, or skips `prepCount` still passes AC1 to AC6.
Critique: the refute answers "the criteria can be met by a module nothing calls" with a check that the module's name appears. That is the same gap, one step removed.
Consequences: CLI fixtures in the sequestered folder must run real git under `.cache/<unique>`, with their own origin and commits by `@example.invalid` (as `c0084/spend-command.spec.luau` does). The fold cases call `buffer.fold` directly.
Recommendation:
- Move the listed CLI fixture cases into `acceptance/` as a sequestered `autospend-cli.spec.luau`, run under AC1 to AC3 and AC6, including the F1, F2, F3 and F4 cases above.
- Replace `keepsMarkOnFold` and `stageOfIgnoresMark` with cases on `buffer.fold` itself: a `mark` line survives `fold(..., true)`, and a `run` after a mark keeps the earlier `begin` stage.
- Mark a row `run` only after a mutant has been run on a prototype (`experiments/prototype.patch`). Otherwise keep it `reasoned`, and name the unrun cases to the human before approval, as the lesson says.
Lesson: z-design/prove-specs-pass-on-a-prototype
Erred: z-design
Upstream: none

### F6 [medium] review-001 F9 not fixed: the zz-rules negative needle is z-idea's sentence and never matches zz-rules
Where: acceptance/docs.spec.luau, "AC4: no typed spend survives in z-raft, zz-rules or z-design step 6"
Evidence: `has(skill("zz-rules"), "before the worktree is removed record \`./zn spend")` is false today, because that sentence is in `z-idea/SKILL.md:22` (`grep -cF` on zz-rules gives 0). The check therefore passes before any edit. zz-rules keeps its typed instructions at:
- `:104`: "`./zn spend <id> --phase capture, prep, design-review or deliver`";
- `:136`: "`capture`: `./zn spend <issue> --phase capture` on the capture branch";
- `:137`: "`prep`: `./zn spend <issue> --phase prep` once, when the issue's design PR is opened";
- `:138`: "`design-review`: `./zn spend <issue> --phase design-review` for the reviewer's run and again for the answering time";
- `:141`: the deliver note.

None of these is checked.
Critique: a vacuous negative needle reads like coverage.
Consequences: `:104` documents the explicit command that the Non-goals keep, so its needle must target only the lifecycle instructions.
Recommendation: replace the needle with the zz-rules texts at `:136`, `:137` and `:138`, and with the deliver sentence at `:141` ("record it before the merge if it should reach main"). Assert each one is present before the edit by running the spec on today's tree and recording that it fails. Keep `:104`'s command row and pin its new "for callers" wording positively.
Lesson: zz-test/absence-scans-cover-every-form
Erred: zz-test
Upstream: z-design

### F7 [medium] New in review-001 F2's fix: the mark's per-file totals have no storage format, and a file missing from the current read is unspecified
Where: c0466.md, Revision, "Per-CLI deltas (F2)" and "Marks (F8)"; acceptance/autospend.spec.luau "a per-file total at the mark makes the row the delta"
Evidence: a buffer `Line` has fixed scalar fields (`buffer.luau:16-31`: `ms`, `kind`, `phase`, `subject`, `wall`, …) and is rendered as tab cells. The Design says the mark "carries each session file's running total" but never says which field holds a path-to-total map, or how a path is escaped. The current read is `filesUnder(kimiRoot, "wire.jsonl", sinceUnix)` (`sessionread.luau:190`), so a wire file present at the mark but not modified since is missing from `now`. The spec does not pin that case. `now[f] or 0` would treat it as shrunk and flag `tokens` unmeasured on every later row once an older kimi session exists in the worktree. Summing only over `now` is the right reading, but nothing requires it.
Critique: an executor must invent the format and choose the edge case, so this cannot be delivered without asking.
Consequences: the format change touches `buffer.render`/`parse`. A mark written by an older engine has no totals.
Recommendation: name the field and its encoding, for example `subject` = `totals <path>=<n>;…` with `%`-escaped paths, parsed by `autospend`. State that a file missing from `now` contributes 0 and is not "shrunk", and that a mark with no totals makes the kimi cells unmeasured. Add cases: `delta({a=100}, {})` is `0, nil`, and a render/parse round trip of a mark whose path holds a space.
Erred: z-design
Upstream: none

### F8 [low] The Checklist Overrides line names c0117:94 twice and leaves out c0116's lines
Where: c0466.md, Checklist (chore), "Overrides"
Evidence: "`c0117/docs.spec.luau:91,94` and `d0415/…:190,192` (lines pinning …) and `tests/acceptance/c0117/docs.spec.luau:94` (the `--begin` sentence)". The Regression guard lists `c0116` lines 33, 48, 61, 206 and 207; the Checklist gives c0116 no lines.
Critique: two lists that disagree invite the executor to narrow the wrong lines.
Consequences: none.
Recommendation: make the Checklist line copy the Regression guard's `Overrides:` list exactly.
Erred: z-design
Upstream: none

Verdict: changes
