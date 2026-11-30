# Review 001: R0159 (final mode)
Inputs: top layer `R0159/1/c0458` at its finish commit ca05c8c5cb982659a8b923ea913249ba1332846a ("c0458: Collapse reviews and tighten caps") and the skeleton commit a33bbc2aa above it; `git diff origin/main...HEAD` (merge base 8f4a50c0d, 99 files); `c0458.md`, its `check.sh`, its four sequestered specs, `guesses.md`, its eight design reviews and its capture (`./zn capture c0458`, commit 1b78199b0); `R0159.md` and its `check.sh`; the zz-review, zz-rules, zz-arch and zz-test skills. `trace.md` is filled (every claim row and every source file).

## What I ran
- `z-nile/check.sh --affected`: GATE PASSED, 1689 passed, 0 failed, 232 spec files, lint 0 errors and 0 warnings, 161 s wall.
- `./zn check c0458`: 4/4 PASS.
- The sequestration diff (Code mode item 2): one line, `A z-nile/.tracker/issues/active/c0458/acceptance/watch.txt`, the file `./zn finish` generates; its 20 paths are the 20 changed source files. No `check.sh` or spec under a tracker folder changed.
- The slow tier, which no gate before the merge runs: the gate's selection for this change holds 100 specs of `z-nile/tests/slow.tsv`. I ran them by path (`cd z-nile && lune run tests/run -- <the 100 paths>`); 99 reported before that run reached its CPU limit, and I ran the last one (`tests/tooling/dispatch-guards.spec.luau`) alone. Five files were red. Two are this stack's (F1). Three are not: `c0114/classified.spec` (2 cases, "two rafts share the slug capture-interview-and-idea-review: R0156, R0091", which is main's own tracker data at the merge base) and `c0116/retired.spec` (1 case, the same classified spec run in its clone); and `c0120/gate-homes.spec` (1 case: the stubbed full gate's `go test` failed in `znile/internal/payload`, `TestSpecialBitsAreComparedToo`; the diff changes no Go file, and I did not run it on main).
- A bounded pure probe (`./zn run --time 60 -- lune run`, a file under `.cache`) of `light.levelsOf` and `easy.raisedBy` (F4).
- `./zn rounds R0159`, `./zn dispatch zz-review R0159 --mode code --dry-run` and `--mode stream --dry-run` (both refused with "zz-review has no mode"), `./zn model code-review --for R0159` and `./zn model code-answer --for R0159` (both exit 2, "not an activity or an alias"), `./zn model final-answer --for R0159` (exit 0).
- `./zn trace R0159 --check` (F3) and `./zn lessons --check` (ok).

## Findings

### F1 [high] Two slow-tier specs that this stack turns red were not edited and not run, and the Verification log says the promoted one is green
Where: `z-nile/tests/acceptance/c0117/dispatch-cli.spec.luau` (lines 288, 306, 325, 385, 438, 446, 478, 505, 542 and 556 drive `--mode code` or `--mode stream`); `z-nile/tests/tooling/dispatch-guards.spec.luau` (lines 135 and 141); `c0458.md`, the `Overrides:` line of the Regression guard and the Verification log; `z-nile/tests/slow.tsv`.
Evidence: both files are in `slow.tsv`, so `z-nile/check.sh --affected`, `./zn finish` and the raft's RC0 never run them, and neither is in `results.txt`. Run by path on this stack, `c0117/dispatch-cli.spec.luau` ends `20 passed, 6 failed`: "a code review prints one record: line for its author's commit…" (`tracker dispatch: zz-review has no mode code (design, raft, final)`), "a design or code reviewer that writes nothing fails the step…" (expected 1, got 0), "a stream review: the dispatcher numbers its review.md into the raft's folder…" (no mode stream), "a stream reviewer that writes no review fails the step…" (expected 1, got 0), "a review run on another CLI lands one review, numbered once…" (no mode stream), "a CLI on quota ends the step…" (expected "quota", got "failed"). These are the six cases the design's prototype run counted ("prototype run: 6 cases red") and that the `Overrides:` line says are "removed or moved to `--mode final`, plus a case that `--mode code`/`stream` is refused". The diff does not touch the file, and the Verification log says it "needed no edit … (green as they are)". `tests/tooling/dispatch-guards.spec.luau`, which the design's list of specs this issue edits names and the diff does not touch either, ends `6 passed, 1 failed`: "a dry run reads .models.toml from git's current origin URL" (its `--mode code --dry-run` is refused).
Critique: the stack would land a red promoted acceptance spec on main, and the one record that should have caught it says the opposite. Nothing before the merge runs the slow tier, so the first to see it would be the watch net after the landing. The tempting fix is to delete the six cases.
Consequences: the cases pin more than the removed modes' names: the single `record:` line and its model, that a reviewer who writes nothing fails the step with its spend line still printed, that an attempt that ends on quota is recorded as `quota`, that a review run on another CLI lands once. Those rules are the final review's now, and these are their only cases at the command; deleting them drops the pins. Moved to `--mode final`, the landed name becomes `final-review-001.md` and the record's subject `"c0010: final-review-001"`. The rules that belonged to a stream review alone (the raft's folder, `--issue` on the record line) have nothing left to pin.
Recommendation: edit `c0117/dispatch-cli.spec.luau` as the `Overrides:` line says. The code-mode cases move to `--mode final` (as this diff moved `d0415/dispatch.spec`'s AC3) and keep every assertion that is not about the mode's name; the stream-only cases go; one new case drives `./zn dispatch zz-review <id> --mode code` and `--mode stream` and expects a non-zero exit, the "zz-review has no mode" text, and no state folder, review file or spend row (Design item 5 promises that, and no case drives it at the command). Move `dispatch-guards.spec.luau`'s two calls to `--mode final`, with the final role's model in its assertion. Then run every slow-tier spec the change selects by path on the finished layer, compare each red with `origin/main`, and replace the log's "green as they are" with that run's result.
Lesson: z-design/guards-name-slow-tier-specs
Erred: zz-execute
Upstream: z-design

### F2 [high] A promoted spec is changed and no `Overrides:` line names it
Where: `z-nile/tests/acceptance/d0416/nested-second-review.spec.luau` (lines 53 and 54 in the diff); `c0458.md`, the `Overrides:` line (document line 137) and the Verification log (document line 220).
Evidence: `git diff --stat origin/main...HEAD -- 'z-nile/tests/acceptance/**'` lists nine promoted specs. Eight are on c0458's `Overrides:` line (`c0111/skill-docs`, `c0117/dispatch`, `c0117/docs`, `c0117/models`, `c0136/docs`, `c0191/docs`, `d0415/dispatch`, `f0399/pick`). `d0416/nested-second-review.spec.luau` is not. Its oracle `refusalFor` builds the refusal it expects from `step = { kind = "settled", number = 1, max = 5 }`, and the diff changes that to `max = 2`: the command now prints "round 1 of 2" for a normal ticket, so the spec is red without the edit. Only the Verification log names it, as an override "beyond the Design's list".
Critique: the edit itself is right; the record is in the wrong place. A promoted spec changes only when its ticket's `Overrides:` line says so and says what it still pins, and that line is what this check reads. The line was built from a grep and from prototype runs of named specs ("A whole-suite run was not made at prep"), which is how this one was missed. I found no other in the fast tier (the affected gate is green) and F1's two in the slow tier. The tempting fix is to leave it in the log.
Consequences: adding it changes the issue document, which makes the trace table stale; F3 already needs a new finish commit and a new `Commit:` line. None beyond that.
Recommendation: add `tests/acceptance/d0416/nested-second-review.spec.luau` to c0458's `Overrides:` line, with what changed (the oracle's design maximum for a normal ticket, 5 to 2) and what it still pins (a settled design review refuses a second dispatched round, in the three places the spec reads the refusal), in the commit that corrects F1's log sentence.
Lesson: z-design/confirm-overrides-with-a-suite-run
Erred: zz-execute
Upstream: z-design

### F3 [high] `./zn trace R0159 --check` fails: `origin/main` moved while the review ran
Where: `./zn trace R0159 --check`; the `Commit:` line of `trace.md`.
Evidence: the check prints `row Commit, commit: table is stale (R0159/1/c0458 is not stacked on the layer below)` and one `… did not run green for this stack` line for each `check.sh` reference in the table, and nothing else: no empty cell, no unknown reference, no case that did not run green, no source file left out. No line names a commit. `origin/main` was 8f4a50c0d when the review started and is cfb11d220 now ("tracker: prep c0455 Lessons staging inbox and prune (#833)", tracker files only: c0455's folder and two other issue documents).
Critique: this is one cause, not thirty: the layer is no longer on main's tip, and a reviewer cannot restack. The table has no other gap.
Consequences: the restack gives a new finish commit, and `Commit:` must name it or the table stays stale. F1's and F2's fixes change the layer too, so they come before that restack; after it the cells that cite `c0458.md` below an edited line (the Verification log lines 212 and 215 that rows S7 and S11 cite) and the edited specs need their line numbers read again.
Recommendation: after F1 and F2 are fixed and the layer is finished again, `./zn restack R0159`, set `Commit:` to the new finish commit, re-read the cited lines, and run `./zn trace R0159 --check` again.
Lesson: zz-review/not-stacked-is-main-moving
Erred: none
Upstream: none

### F4 [medium] The walk, `done` and `stop` judge a raft's Level lines against different member lists
Where: `z-nile/engine/workread.luau:435` (the raft document's `issues:` list); `z-nile/engine/lightgit.luau:177` (`memberMaps`, from `store.members`: every issue whose `raft:` names the raft), read by `lightgit.raisedOf` for `stop` and `lightgit.of` for `done`; `c0458.md` Design item 10 ("so the walk, `stop` and `done` agree").
Evidence: an emergent issue names its raft in `raft:` and is never added to `issues:` (R0038 lists `[c0107]` and c0108 names it; R0047 with c0131 and R0075 with c0244 are the same shape), and it exists only on the layer branch, so `./zn done` (run in the raft's worktree) counts it, and the walk and `./zn stop` (the main checkout) do not. Probe, for a raft of one risky ticket c0107 with a full design and an emergent c0108. A review whose only such line is the bare own-level line (`risky`, which the brief says raises nothing): the walk's list gives `raised=[] problem=nil`; `done`'s list gives `problem=a review has the line "Level: risky": name the ticket (Level: <ticket> <level>) in a raft of several`. So the walk goes on to `done`, and `done` refuses a line the walk accepted. A line that raises the emergent ticket to risky by name (it has no design review, which is what the brief asks the reviewer to judge): the walk's list gives `problem=… no ticket c0108 in the raft` and the walk stops; `done`'s list gives `raised=[c0108=risky]`; `stop` reads main, where c0108 does not exist, and refuses with the walk's problem.
Critique: on `origin/main` all three passed the same texts to `easy.raised`, which took no member list, so they could not differ. Now the grammar depends on how many tickets the raft has and which ids it holds, and each caller counts them its own way. One function builds the two maps (`light.levelsOf`), as the Design says, but it is fed two different lists. The tempting fix is to make `lightgit` read `issues:` and stop there.
Consequences: with `issues:` everywhere an emergent ticket can never be named; a reviewer's line for it stops the raft until a review file is edited. With `raft:` back-pointers everywhere, a raft of one listed ticket plus an emergent issue stops accepting the bare line, and `stop` still cannot see a ticket that exists only on the layer. `stop`'s raise path gives back only the claimed set, and `publish.raiseEdit` requires the raft's `issues:` to be exactly the raised and released ids, so a raised emergent ticket fits neither.
Recommendation: one function gives all three callers the member list, from the raft document's `issues:` list, beside `light.levelsOf`. The Design says in one sentence what a line that names an emergent ticket is: a problem whose text says the ticket is emergent and is judged with its raft, not "no ticket … in the raft". Cases in `light-path.spec`: the single-ticket and the three-ticket fixtures with an emergent issue added on the layer (`./zn new issue d <slug> --raft <R>`), and a review with no such line, with a bare own-level line (single raft), and with a line naming the emergent ticket; `work next`, `done` and `stop` are each asked and must give the same answer.
Lesson: zz-arch/judges-of-one-state-change-together
Erred: zz-execute
Upstream: z-design

### F5 [medium] zz-rules' Dispatch section still describes the removed modes, the removed activity and the stream review
Where: `z-nile/skills/zz-rules/SKILL.md`, lines 184, 186 and 193; `acceptance/docs.spec.luau` (AC3's second case).
Evidence: line 184, the Steps bullet: "`zz-review` (the two step keys keep their stored names, c0436) (modes `design`, `raft`, `code`, `stream`)". The two removed modes are named and `final` is not. Line 186: "design-review, raft-review, code-review, final-review and idea-challenge take an alias from it" (the same sentence in `.models.toml`'s comment was corrected in this diff). Line 193, the Spend bullet: "a code or stream review's as the `./zn commit … --phase code-review --model <id>` line it prints for the author" (it is the final review's now; the dispatcher's own comment was corrected). AC3's case passes because it reads only the form `--mode a|b|c`.
Critique: AC3 says no skill names the removed modes. zz-rules is the skill a worker reads for dispatch, and it names two modes the command refuses and leaves out the one every raft now uses. Implementation step 9's sweep greps `stream` and `code-review`, which hit all three lines. The tempting fix is to patch line 184 alone.
Consequences: none beyond the three sentences; `rounds-skills.spec` and `models-skills.spec` pin other sentences of those paragraphs and stay green when only these words change.
Recommendation: correct the three passages (modes `design`, `raft`, `final`; the review activities without code-review; "a final review's") and pin the first in a tooling case, since the sequestered `docs.spec` cannot be edited: `models-skills.spec` asserts that zz-rules' Steps bullet names the three modes and neither removed one. Then rerun step 9's sweep and read every hit.
Lesson: z-design/restated-rules-move-together
Erred: zz-execute
Upstream: z-design

### F6 [medium] `./zn rounds <R-id>` still defaults to the code review and tells the worker to run one
Where: `z-nile/engine/roundscmd.luau:116` (a raft's default kind) and `:94` (the text); `z-nile/engine/main.luau:148` (usage); `z-nile/tests/tooling/rounds-dispatch.spec.luau:248`.
Evidence: on this stack `./zn rounds R0159` prints `R0159 code: no review yet; run code review round 1 of at most 3`; with `--kind final` it prints the right line. The diff edits the case that pins this text only to change its number ("of at most 5" to "of at most 2"), so an instruction to run a review that no longer exists is pinned as correct. `roundscmd.luau` is not in the diff. Design item 2 says `./zn rounds --kind code` stays, for old files, and does not say what a raft's default is.
Critique: zz-execute now writes `./zn rounds <R-id> --kind final`, so a worker who copies the skill is right. One who types the command as the usage line gives it is told to run a round that `./zn dispatch` refuses and no activity delivers. The tempting fix is to delete the code kind.
Consequences: the code kind is how the command reads an old raft's `review-NNN.md`, and `rounds.KINDS.code` feeds the board and `./zn metrics`, which the Non-goals keep; deleting it breaks reading history. Changing only the default leaves `--kind code` on a raft with no old file still saying "run code review round 1".
Recommendation: a raft's default kind is `final`. For the code kind, a `file` step is worded as history (no per-layer review was filed, and none is since c0458) instead of an instruction; `answer`, `settled` and the other steps keep reading old files as they do. Cases in `rounds-dispatch.spec`: `./zn rounds <R>` with no kind prints the final review's line; `--kind code` with no old file does not say "run code review".
Erred: z-design
Upstream: zz-review

### F7 [medium] No case reaches `validateMoves`' call of `publish.raiseWhole`
Where: `z-nile/engine/publish.luau:644`; `acceptance/publish.spec.luau:163`; `c0458.md`, the Rules and mutants row "the raft and its members move together".
Evidence: `grep -rn "raiseWhole\|move together" z-nile/tests z-nile/.tracker/issues/active/c0458/acceptance` finds only the pure case at `publish.spec.luau:163`, which calls the function directly. No spec passes a `raise` option to `publish.commit`: the two specs that build a `Raise` value (`publish.spec.luau` and `light-publish.spec.luau:390`) hand it to `publish.raiseEdit` or `raiseWhole` directly. The only publishes that carry one are `./zn stop` in `light-path.spec`'s stop cases, and each of those is whole. So no assertion can see whether `validateMoves` calls the rule. The row's recorded mutant is "`raiseWhole` disabled", which the pure case kills; "the call dropped" was not run. Without the call, a publish that empties a raft and leaves a released member out of the change set passes: `raiseEdit` judges the raft's document alone (its `issues:` equals the raised and released ids), the member's folder is not a moved source, and origin would hold an empty raft in the backlog and a member in `active/` that still names it.
Critique: the guard's rule is "all or none". The function that states it is tested and the place that enforces it is not. The inline rule on `origin/main` had the same gap, but this change widens the exception from two documents to a whole raft, and the Design calls the move all-or-nothing. The tempting fix is another pure case.
Consequences: none for the code. The case needs a change set built by hand, as `light-publish.spec`'s other rules do through `publish.commit`.
Recommendation: one case in `tests/tooling/light-publish.spec.luau` publishes, with the `raise` option, the raft emptied and the raised ticket but not the released member, and expects the refusal "the raft … and every raised and released member move together" with `origin/main` unchanged; and its mirror with the raft's document left out.
Lesson: z-design/spec-design-correspondence
Erred: z-design
Upstream: zz-review

### F8 [medium] Nothing acts any more on a light raft whose diff outgrew the light rule; it is still computed, then dropped
Where: `z-nile/engine/workread.luau:410` (`lightWhy`, from `lightgit.reason`); `z-nile/engine/lightgit.luau:216` (`Verdict.light`, `why`, `claimed`); `z-nile/engine/main.luau:5472` (`done` reads only `levelProblem` and `raised`); `z-nile/engine/light.luau:16` and `:27`; `c0458.md`, the Verification log's deviation on `./zn done`.
Evidence: `grep -n "lightWhy\|r\.light" z-nile/engine/work.luau` finds the two type fields and nothing that reads them for a raft, and `cmd.done` reads `lightVerdict.levelProblem` and `.raised` only. So for a raft marked `light: true` the walk still runs `lightgit.reason` (a `git diff --numstat` of the stack) on every `work next`, `done` runs it once more, and the answer changes nothing. On `origin/main` a raft readied by `./zn ready <issue>` whose diff changed a file of `light.PROTECTED` (`zn`, the fence, the hooks, the engine files that hold the easy path's rules), a promoted acceptance spec, or more than `light.BOUND` lines was asked for a code review, and `done` refused until one was filed; `light-path.spec`'s cases for that are rewritten in this diff to expect no such answer. With this stack that raft gets the one review every raft gets, at its level: easy, so the `light` model and a cap of one round, with a short note and no design review behind it, and nothing tells that reviewer that the diff left the light rule.
Critique: `light.luau`'s header still says the diff rules "are what keep 'easy' honest", because the risk is set by the author's branch. Design item 2 decided only that the lapse text goes. Taking `done`'s refusal out is the build's deviation; its reason holds for the refusal as worded (it asked for a review that can no longer be filed) and does not say what replaces the check. The tempting fix is to delete the dead computation.
Consequences: deleting it leaves `light.PROTECTED` and `light.BOUND` as lists nothing reads for a built raft, and `easy-path.spec`'s case "the files that hold the easy path's rules are protected" pinning a rule with no effect. Keeping a refusal in `done` under new words would stop a raft with no way forward. Telling the reviewer needs the reason in `work.forRaft`'s three final-review answers (it has `r.lightWhy`) and in the dispatched final prompt (the dispatcher can ask `lightgit.of`, as the removed `lightFinal` did).
Recommendation: give the measured fact one reader. When a raft marked `light: true` is not light at its tip, the final-review answers and the dispatched final prompt say so with the reason (readied as easy; its diff now changes this file, or this many lines: judge whether the ticket is still easy), so the reviewer who decides the raise was told. Cases: `light-path.spec`'s grown raft (`f0420-light-grow`) and a raft that edits a protected file expect the reason in `work next`'s final-review answer and in the dispatcher's dry run. If the author would rather drop the diff rules for built rafts, that gives up a check and is not a wording change: it goes under `## Open to the human` with what it gives up.
Erred: z-design
Upstream: zz-review

### F9 [low] The rule that skips a leftover code-review activity table has no case of its own
Where: `z-nile/engine/models.luau:569` and `:756`; `z-nile/tests/tooling/work-order-can.spec.luau:59` and `:78`.
Evidence: a search of `z-nile/tests` for `RETIRED` and `activities.code-review` finds only the fixture of `work-order-can.spec.luau`, which the diff did not touch (the design's list of specs to edit names it) and whose comment still says "its next action is the code review, round 1". That fixture parses only because of the skip, so the skip is pinned by a leftover.
Critique: the rule is right for the switch-over (this engine reads `origin/main`'s file, which holds the table until this lands) and is recorded as a deviation. The next edit of that fixture removes its only pin with no red.
Consequences: none.
Recommendation: one case in `models-activities.spec`: a file with `[activities.code-review]` parses, `models.isActivity("code-review")` is false and resolving it is refused, and another unknown activity table still fails the parse. Correct the fixture's comment.
Erred: zz-execute
Upstream: none

### F10 [low] `./zn model final-review --for <R>` guesses the builder's model only for a light raft, in the old words
Where: `z-nile/engine/modelcmd.luau:222` and `:284`; `z-nile/engine/dispatcher.luau:1039`.
Evidence: the dispatcher now guesses the builder's model for every final review that has no build row (Design item 3). `./zn model final-review --for <R>`, the interactive session's way to the same answer, still does it only for a raft marked light, and says "this raft took the light path, so its final review is the only review of the code". For R0159 it printed only "the writer's model could not be read (R0159 has no build spend row with a model): same-model is not reported".
Critique: two commands that answer one question differ by path, and the sentence restates a rule this ticket made true of every raft.
Consequences: `light-path.spec`'s two N4 assertions pin the present answers and change with it.
Recommendation: make the guess and its note for every raft's final review in `modelcmd`, in the dispatcher's words, and update the two N4 cases.
Lesson: z-design/restated-rules-move-together
Erred: z-design
Upstream: none

### F11 [low] The rollback instruction names a commit that does not exist
Where: `R0159.md`, Risks & rollback ("is its own commit and can be reverted alone"); `c0458.md` Design item 7; the Verification log's deviation on the separate cut.
Evidence: the layer is one commit (ca05c8c5c); the log says `./zn finish` squashed the cut with the rest. A revert of the cut by hand also turns red the specs that pin the per-level table (the promoted `caps-modes.spec` case AC4, `models-pin`'s two expected files).
Critique: the owner's instruction for undoing the cheaper final review cannot be followed as written. Low, because the log says so.
Consequences: none.
Recommendation: under the raft's "Addressed during execution", say that the cut is three hunks (the `ONE_SETTING` line, the `[activities.final-review]` block, the pin fixtures' final-review lines) and name the specs a revert of it alone turns red.
Erred: z-design
Upstream: none

## Code checks
- Correctness: the affected gate and `./zn check c0458` are green. Read against edge cases: F4, and F1 for what the gate does not run. `publish.raiseEdit` fails closed on each rule I tried by reading (a ticket with no `risk:` line raised to risky is accepted, the key is appended; an empty `risk:` value is refused). `easy.raisedBy` refuses every malformed line I probed (a ticket followed by a colon, a word that is no level, a ticket not in the raft) and ignores case and a trailing full stop.
- Sequestration: passes. The only addition is the generated `acceptance/watch.txt`.
- Weak tests: F7 and F9; AC3's mode pin reads one spelling only (F5). The sequestered walk, caps and publish cases each fail on a real mutant by my reading (the code-state loop of AC5, the thirteen names of AC6, the one-rule-per-line refusals of AC4).
- Design adherence: eight deviations are recorded with reasons. I accept the skip of the leftover table (F9 for its case), no mode read as design mode, the ignored `PromptInput.light` field (the sequestered AC6 passes it), `app/index.html` and the Go test left alone, and `stop` refusing a raise that names an unclaimed ticket. The separate cut is F11 and `done`'s removed refusal is F8. Not done as designed: F1 (the Overrides edits) and F4 (the member list).
- Architecture rules: `easy.raisedBy`, `light.levelsOf` and `publish.raiseWhole` are pure; the reads are in `workread` and `lightgit`; no new require edge. One reader of the Level line (`levelValue`). F4 is the one place where "one reader" does not hold in effect.
- Performance: F8 (a diff per walk whose answer nothing reads). Nothing else grows.
- Judged criteria: none (below).
- Repository safety: the diff changes no fence, hook, jail or `ac.sh` file and no `check.sh`'s own commands; the new cases build their repositories with the existing fixture helpers under `.cache`; no spec sets a `PICKMAN_TEST_*` or `PICKMAN_FENCE_*` variable, starts a model CLI or leaves the process group. `publish.luau` is a guard and is changed on purpose: AC4, with F7.
- Everything in the first round: this review is the whole diff.
- Lessons: F1, F2, F4, F5, F7 and F10 each repeat an existing lesson. The one lesson the author added (a note on `zz-execute/rebase-an-unfinished-layer-onto-main`) is one a different raft could fail, and its `when: build` fits a build step.
- ruling line: the diff adds no `shipped:` key and no `Ruled (user, …), shipped: no` line to a tracker document.
- Bounded commands: no script, spec or step in the diff starts a process nothing stops; the checks run the spec runner. My own probe ran through `./zn run`.
- Overrides: F1 and F2. The other eight changed promoted specs are named and each keeps what it pinned for the modes that remain.

## Designs nobody reviewed
c0458 is the raft's one ticket and has a passing design review (`design-review-008.md`, approve, at risky), so there is no design to judge here and no ticket to raise. Its Problem and Solution match its capture word for word.

## Judged criteria (final mode)
None: c0458 lists no Judged criterion.

Verdict: changes
