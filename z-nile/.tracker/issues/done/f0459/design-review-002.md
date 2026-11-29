# Review 002: f0459 (design mode)
Inputs: commit 015aedbc4 on `prep-agy-session-adapter-and-gemini-lineup` (revision 2, b286050a8, and the refute's consequences clauses); `design-review-001.md`, `design-refute-001.md`, `f0459.md`, `guesses.md`, `harvest.md`, `check.sh`, the nine acceptance specs, `experiments/prototype.patch`, `experiments/mutants.py`, `experiments/E9-pindiff.luau`; `./zn capture f0459` (ffca2bc69, no marker); origin/main 0a0ce27d6; the skills zz-execute, z-design, z-raft, z-code and zz-rules where the fixes name them.

Round 2: it checks the answers to round 1. Every answer is `fixed`; there is no refutation to accept or re-raise.

What I ran and what it showed (a scratch clone under this worktree's `.cache`, origin/main 0a0ce27d6 with `experiments/prototype.patch` applied; the patch applies clean):
- The nine sequestered specs, one at a time: 65 of 66 cases pass. The one red case is AC2's scan, and its hits are exactly `model-cmd`, `review-record`, `ruling-wording` and `work-can`, as E8 records.
- `experiments/E9-pindiff.luau` under `./zn run --time 120`: 1208 lines, 140 changed, all in agy's section, none outside it.
- The F10 search: 16 tooling specs, as recorded. No promoted spec names agy, a Gemini id, the variable or the waiting wording but c0117's `models.spec`, and no spec passes a session variable through a dispatch.
- The capture against the document's Problem, Non-goals and Solution: the same text.
- Six mutants the table does not list, each applied to the prototype and its specs run (F1 and F2 below); two were killed (a claude step keeping its parent's session id; `done` judged for a member).
- Two probe specs on the prototype's own fixtures (the helpers of `guard-commands.spec`, the fake agy): the results are quoted in F1, F3 and F4.
- Not run: a real `agy` call (E5 to E7 are the author's), the Go test, the affected set and the gate.

Round 1's findings:
- Closed, the fix is real and I found nothing new in the lines it touched: F5 (the fixtures and the prototype run), F6 (the transcript is read only for an interactive agy session, and a step's environment carries no session variable: the case fails when only agy's variable is cleared), F8, F9, F10, F11, F13, F14, F15, F16.
- F12: the 40 rows are `run` and the record matches; the rules that still have no row or a surviving mutant are in F1 and F2.
- F1, F2, F3, F4 and F7: fixed in the main, with defects in the lines the fixes added. They are F1 to F5 below.

### F1 [high] `./zn model trace` and `./zn model fix` from an agy session on another model print `run=dispatch` and then die with exit 2
Where: `experiments/prototype.patch` line 664 (`modelguard.luau`, `local WRITER = { ["final-answer"] = "code", ["design-answer"] = "design" }`) against `z-nile/engine/models.luau:110` (`WRITER_OF`: design-answer, final-answer, trace, fix); `modelcmd.run`'s hand-off; Behaviour 6 ("an answer, trace or fix takes its writer's"); `acceptance/model-delegation.spec.luau`; `z-nile/skills/zz-execute/SKILL.md:34` and `:75`.
Evidence: on the prototype, in a started raft of one normal issue, from an agy session whose transcript says `gemini-4-carbon-high`:
- `./zn model fix --for <issue>`: stdout `activity=fix level=normal cli=agy alias=light model=gemini-4-hydrogen-high effort=- context=- subagent=- session=gemini-4-carbon-high run=dispatch`, stderr `model: fix has no dispatch step`, exit 2.
- `./zn model trace --for <R>`: the same line for `trace`, stderr `model: trace has no dispatch step`, exit 2.
- `./zn model final-answer --for <R>` and `./zn model code --for <issue>`: exit 0 and the `z-code` line, as designed.
`models.delegated` reads `models.WRITER_OF`, so the field is added for `trace` and `fix`; `modelguard.dispatchLine` reads its own two-key table and raises. All nine sequestered specs pass on this prototype. And no case asks `./zn model` for any activity but design, design-review and idea-challenge: a mutant that drops the hand-off field for code, raft, final-review and raft-review (in `modelcmd.run`, `and activity ~= "code" and activity ~= "raft" and activity ~= "final-review" and activity ~= "raft-review"`) leaves `model-delegation.spec` at 6 passed, 0 failed.
Critique: zz-execute tells the session to ask exactly these two: "`./zn model fix --for <issue>`" for a fix of a layer and "`./zn model trace --for <R-id>`" for the trace and its fixes. AGENTS.md says "on exit 2 stop and show the error", so the lead stops where the Design says it hands the work on, and stdout has already told it to dispatch. AC7 passes for it, and Implementation step 1 starts from this patch. The tempting fix is two more keys in modelguard's table.
Consequences: two tables of one fact differ again at the next answer activity or the next step. A line printed before the command dies is read by an agent that looks at stdout only.
Recommendation: one table. Export the writer map from `models` (for example `models.writerOf(activity)`) and have `modelguard.target` and `dispatchLine` use it; delete modelguard's copy. In `modelcmd.run`, build the dispatch line before anything is printed, so a failure prints no `run=dispatch`. Cases through the real `./zn model`, on a mismatch, for every entry of `models.DISPATCH_STEP` and for `design-answer`, `final-answer`, `trace` and `fix`: exit 0, the field, and the exact dispatch line with its item (the raft for a raft's step). One Rules row with a mutant that drops `trace` from the map, and one for the field per activity (the mutant above).
Lesson: zz-test/seed-every-enumerated-case
Erred: z-design
Upstream: none

### F2 [high] AC6 still passes for a guard that skips `status prepared`, keys a raft's `status` as an issue's, or skips a deliver commit (F4, re-raised in part)
Where: `acceptance/guard-commands.spec.luau`; `acceptance/modelguard.spec.luau`; the refute's F3 and F4 answers ("`status prepared` and the raft-level `status` keys are pinned in the pure spec only (their fixture needs a drafted design or raft; the edge code is the same call)", "a mixed-risk raft end to end is not a case"); Rules rows M27 and M29.
Evidence: three mutants of `engine/main.luau` on the prototype, each with `modelguard.spec` (11 passed, 0 failed) and `guard-commands.spec` (10 passed, 0 failed):
- `if to == "preparing" then` in place of `if to == "preparing" or to == "prepared" then`: `status prepared` is not guarded.
- `guard(\`status-{to}\`, id)` in place of the `store.isRaftId(id)` choice: a raft's `status` is judged as a design.
- the guard call skipped when `phase == "deliver"`.
AC6 names `status prepared` and `commit`. The reason the refute gives does not hold for the refusal: in the claim fixture, a claim on `gemini-4-hydrogen-high` followed by `./zn status <id> prepared` from `gemini-4-carbon-high` is refused with Behaviour 8's line (I ran it), and it needs no drafted design, because the guard runs before `setStatus`. M29 (a layer's commit judged for the raft) is killed only by the id in the refusal's text: the fixture's raft has one normal issue, so the issue's level is the raft's. A guard that takes the raft's level and prints the issue's id passes.
Critique: this is the criterion round 1 called the risk of the ticket, and the two guarded commands with no command case are the ones whose refusal text is the longest. The tempting fix is one more pure case.
Consequences: the raft key cannot be seen in a fixture whose `[activities.raft]` equals `[activities.design]`: the fixture's table must give them different aliases at the level used. A layer below its raft's level needs a raft of two issues at two risks.
Recommendation: cases through the commands:
- `status <id> prepared` on another model: refused with Behaviour 8's words, and the issue's status on origin/main and the worktree's document unchanged;
- `status <R> preparing` on another model, in a fixture whose raft setting differs from design's: `raft for <R>` and the `z-raft` line;
- `commit --phase deliver` on another model: refused, nothing staged;
- a raft of an easy and a normal ticket: the easy layer's `commit` and `finish` pass on `gemini-3.8-flash-high` and are refused on `gemini-4-hydrogen-high`, with the expected model in the text (F5 decides the other rows of that fixture).
One Rules row and mutant for each (the three above, and "the raft's level for a layer").
Lesson: zz-test/pin-call-site-arguments
Erred: zz-test
Upstream: z-design

### F3 [medium] The review-file rule refuses reviews an agy lead must file, and the way out it prints is refused by the round rule
Where: Behaviour 7 (`commit-final-review`: "nil also when the dispatcher's record names the expected model and the commit's `--model` is that model"), Behaviour 8 ("A review file: ... run <line>, then the commit line it prints"), G7; `modelguard.check` in the patch (`f.recorded == f.expected and f.flag == f.expected`); `cmd.commit`'s `reviewFile = if phase == "code-review" then ... else nil`; `z-nile/engine/dispatch.luau:145-170`.
Evidence, on the prototype's raft fixture, from a lead whose transcript says `gemini-4-hydrogen-high`:
- A review the dispatcher recorded on another CLI. The buffer row is `phase code-review`, the raft, `final-review-001`, model `claude-opus-5-5` (what `./zn dispatch zz-review <R> --mode final --cli claude` appends), and the lead runs the line the dispatcher printed, `./zn commit -m "<R>: final-review-001" --phase code-review --model claude-opus-5-5`. Refused: `commit: this agy session runs gemini-4-hydrogen-high, and final-review for R0001 runs on gemini-4-argon-high: a final review's file is committed with the model the dispatcher recorded for it; run ./zn dispatch zz-review R0001 --mode final --cli agy, then the commit line it prints`. The dispatcher did record a model for it.
- A review a second agy terminal on `gemini-4-argon-high` wrote in its own session (AC7 offers that worker the review, and the model is its own). zz-review tells a reviewer to write the file and never commit; the author commits. There is no dispatcher row, so the author's commit is refused the same way (the spec's own "no record" case).
- The way out. With `final-review-001.md` in the folder, `./zn rounds <R>` answers `final: answer final-review-001.md in final-refute-001.md`, and `dispatch.filing` refuses a further review on that step before any reviewer starts ("is not answered: answer every finding in its refute file before round 2"; with an approving file, "settled the review ... there is no further round"). The refusal is printed only when the commit adds that file, so the file is always there. I ran `rounds`; the filing refusal is read from the code, because the raft fixture has no origin and the dispatch dry run stops there.
- The phase decides, not the file. `./zn commit -m "<R>: final-review-001"` with no `--phase`, adding the same file, from the same session: committed. A lead that wrote the review itself files it by leaving the flag off.
Critique: the rule exists so a dispatched reviewer's file can be filed by the lead (round 1's F2). It tests the record against agy's own model for the activity, which is a second check of what the dispatcher already resolved, and it fails for every reviewer that is not a dispatched agy step. The tempting fix is to drop the record and trust `--model`.
Consequences: a record on another CLI's model cannot be checked against agy's table, so the rule must trust the dispatcher's row as it trusts a dispatched step. A review written in another interactive session has no record at all, so either that session files it or the rule needs another proof. A commit that adds a review under another phase needs its own answer.
Recommendation:
- A commit that adds `final-review-NNN.md` passes when the dispatcher's row for that stem exists and `--model` is the row's model, whatever CLI ran the reviewer; a case with a row on a claude model.
- Decide and write, as a guess the owner reads, who files a review that an interactive reviewer session wrote: that session (its transcript's model is the review's, and the refusal says so), or nobody (the review is run again through the dispatcher). Say it in the refusal.
- The refusal names a way out that runs: when this session wrote the file itself, remove it and run the dispatch line; when `--model` is not the recorded model, pass the recorded one. One case follows each printed way out to a pass, in a fixture with an origin and the fake reviewer.
- A commit that adds a final review's file with any other phase is refused with the `--phase code-review` line; a case.
Rules rows and mutants for each.
Lesson: z-design/refusals-name-a-way-out-that-works
Erred: z-design
Upstream: zz-review

### F4 [medium] The hand-off line fails for a design the session has already claimed, and the raft's `status prepared` refusal names a command and a worktree that are not z-raft's
Where: Behaviour 6 (the stderr line of `./zn model`), Behaviour 8 (`status prepared`: "give the claim back with ./zn status <id> new, then run <line>: the step works in this same worktree and starts from the draft"), G9, Behaviour 10's AGENTS.md and z-work sentences; `z-nile/skills/z-design/SKILL.md:16`, `:25` and `:68`; `z-nile/skills/z-raft/SKILL.md:13` and `:53`; `z-nile/engine/dispatcher.luau:1127`.
Evidence:
- z-design claims first (`./zn status <id> preparing`) and asks `./zn model design --for <id>` after, and asks `./zn model design-answer --for <id>` after the review. On the prototype, with the fake agy: an agy session on `gemini-4-hydrogen-high` claims c0010; its model then no longer fits (G9's raised risk, or a `/model`); `./zn model design --for c0010` prints `run=dispatch` and `model: this session runs gemini-4-carbon-high: run ./zn dispatch z-design c0010 --cli agy in the background and follow it with ./zn dispatch status c0010`. That dispatch starts the step and spends its tokens, and the step's own claim answers `c0010 is preparing on origin/main: cannot move to preparing` (exit 1). After `./zn status c0010 new` the same dispatch claims (exit 0). Behaviour 8 knows this for `status prepared` ("since the dispatched designer must claim"); the line `./zn model` prints, and the two document sentences, do not say it.
- For a raft, the refusal prints the same words with `z-raft`. z-raft gives a rafting claim back with `./zn release <R-id>` (Giving up), and it works in `./zn worktree raft-<slug>`, "any short slug, for example `raft-backlog`". The dispatcher's z-raft works in `raft-<lowercased id>` (`dispatcher.luau:1127`). So "this same worktree" holds only when the session happened to pick that name, and the draft raft documents, which `status <R> prepared` carries by the PR and publishes nowhere, stay in the session's worktree. I read these; no case runs a raft's `status` at all (F2).
Critique: G9 sends a designer whose risk was raised to exactly this hand-off. The tempting fix is to add "give the claim back" to the stderr line always, which is wrong for a session that holds no claim.
Consequences: `./zn model` has to know whether this checkout holds the item's claim (the stamp `status` compares), or the dispatched designer has to accept its own checkout's claim. A raft's draft has to reach the dispatcher's worktree, or the line has to name the session's.
Recommendation: choose one and pin it. Either the dispatched z-design and z-raft steps take over a claim this checkout holds (then no give-back is printed anywhere, and Behaviour 8's `status prepared` text loses it), or `./zn model` and the refusal print the give-back when the checkout holds the claim: `./zn status <id> new` for an issue, `./zn release <R-id>` for a raft. For a raft, say where the dispatched step works and what the person does with the draft. Cases with the fake agy in its `claim` mode: claimed issue, the printed words followed, the step's claim exits 0 and the draft file is still in its worktree; the same for a raft.
Lesson: z-design/refusals-name-a-way-out-that-works
Erred: z-design
Upstream: none

### F5 [medium] In a raft of tickets at different levels, the table judges a fix, the last deliver commit and `done` for another item than zz-execute names
Where: Behaviour 7's table (the `commit` rows on a layer branch, "any other `commit --phase code-review`", `done`), G10, G16; `z-nile/skills/zz-execute/SKILL.md:34`, `:80`, `:84` to `:89`; `z-nile/engine/roundscmd.luau:34-63`.
Evidence: the rows, each read off a case I ran on the prototype (`code for <issue>` for a layer's commit, `final-answer for <R>` for an answer commit, `code for <R>` for `done`), and `levelOf` (a raft's level is its members' highest). Take a raft of a normal ticket and, on top, an easy one (`gemini-4-hydrogen-high` and `gemini-3.8-flash-high`):
- A fix of the easy layer after the review. zz-execute: "`./zn model fix --for <issue>`", so `gemini-3.8-flash-high`; the fix is committed "by `./zn commit --phase code-review`", which the table judges as `final-answer` for the raft: `gemini-4-hydrogen-high`. Refused.
- Phase 5 step 4's `./zn commit --phase deliver` comes after the answers, on the top layer: judged for the easy issue. A lead on the answers' model is refused, and the next command, `./zn done`, is judged for the raft again.
An interactive lead cannot finish such a raft without a `/model` between commands, and Behaviour 9 says the daemon then hands it nothing. No fixture has two levels (F2), so I did not run this end to end.
Critique: round 1's F3 was this defect for a layer's build; its recommendation put `deliver` on the layer's issue and left the fix out, and G10 tells the owner only about a build. The tempting fix is to move one more row.
Consequences: a rule that accepts two models on a layer branch must name both in its refusal and in `./zn model`'s terms; a rule that keeps one item per key must change what zz-execute tells the session to ask.
Recommendation: write the rows for a fix (`--phase code-review` on a layer whose issue is below the raft's level), for a deliver commit and for the trace, and choose: on a layer branch a build, deliver or answer commit passes on either the layer issue's code model or the raft's (the two models `./zn model` names for work committed there), with both in the refusal; or one item per key and zz-execute's sentences changed to ask about that item (then `models-skills.spec` and the promoted specs that read zz-execute are checked again). Extend G10 with the choice. Cases in F2's two-level raft: the fix, the deliver commit and `done`, each on both models.
Lesson: z-design/a-guard-matches-each-caller-of-its-command
Erred: z-design
Upstream: zz-review

Verdict: changes
