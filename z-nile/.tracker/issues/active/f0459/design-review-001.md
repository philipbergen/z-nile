# Review 001: f0459 (design mode)
Inputs: commit 48b69cad1 on `prep-agy-session-adapter-and-gemini-lineup`; `z-nile/.tracker/issues/f0459/` (`f0459.md`, `check.sh`, `guesses.md`, the seven acceptance specs, `experiments/E1-lineup.luau`, the idea review); `./zn capture f0459` (capture ffca2bc69, no marker); the engine, Go and test-library files the Design touches; the skills zz-rules, zz-arch, zz-test, z-design, zz-execute, z-work and z-raft.

What I ran and what it showed:
- `./zn check f0459`: 0 of 7, each failing on an assertion or a missing module, as it should before the code exists.
- E1 again, under `./zn run --time 60`: the same answers as recorded.
- The Overrides check, per touched path (`lune run z-nile/affected -- <path>` and `grep -rlF` over `tests/acceptance`, also by basename): no promoted spec pins agy's ids, the variable, the adapter list or the unguarded commands. `Overrides: none` holds on today's main (F9 is about what lands later).
- E2 on the live transcript: 396 `PLANNER_RESPONSE` lines, all `DONE`, each with `model`; a line is written once and never rewritten. The six lineup ids are all in `tests/fixtures/models/agy-models.txt`.
- Scope: the title, Problem, Non-goals and Solution are the capture's, word for word.
- Not run: E5 and E6 (they start a real model CLI), and whether the dispatcher accepts a worktree with uncommitted work (F7 asks it).

### F1 [high] The delegation never triggers: `./zn model` exits 1 on an agy model mismatch and `work next` filters by the session's model, and the Design changes neither
Where: `f0459.md` Behaviour 6, Interfaces (`sessionModel` "keeps its signature"), AC7; `z-nile/engine/modelcmd.luau:236` and `:289-294`; `z-nile/engine/models.luau:1714-1724`; `z-nile/engine/workerlive.luau:312-322`.
Evidence: `modelcmd.run` hands the session's model to `models.resolveReview`, and `resolveIn` answers nil when `spec.model ~= session` on a CLI with no subagents. `run` then exits 1 with "waiting for a worker with ...". `tests/tooling/model-cmd.spec.luau:334-341` pins exactly that. The Design changes only where `session` comes from (the transcript, not the variable). So an agy session on `gemini-4-hydrogen-high` that runs `./zn model final-review --for R0001` still gets exit 1 and the waiting line, and Behaviour 6 says "exit 1 still waits". The case Behaviour 6 delegates on, "`./zn model` exits 0 with a model that is not its own", cannot occur. `./zn work next` stops earlier still: `workerlive.capability` builds its filter with `workcan.of(layers, cli, session)`, so the answer is `wait: waiting for a worker with ...`, and z-work step 6 ends the session on that line. The AC7 spec greps three documents for strings, so it passes. Nothing prints the session's own model either: the model line names the needed model only, so the agent has nothing to compare.
Critique: the fifth Solution bullet (hand the activity to a dispatch, don't wait) is not delivered, and the fourth Problem bullet stays true after the ticket. The tempting fix is to reword the documents to "on exit 1 with a session reason, dispatch", which makes an agent parse stderr prose and still leaves `work next` answering `wait`.
Consequences: (1) the filter must change with the command: `canFor`, `capability` and the registration's `--can`; (2) `models.waiting` still words agy as "agy running <model>", which is no longer what the queue waits for; (3) tooling specs pin the old answers (`model-cmd.spec` :299-346, `work-can.spec` :591-640, `models-review-table.spec` :275, the pin's expected files); (4) a dispatch started from the session needs the agent credential and runs for hours as one command; (5) a headless step never guesses and stops at `questions.md`, where z-work's guess mode would have gone on.
Recommendation: state the contract in the Design and pin it through the real command, in a fixture with a transcript.
- `./zn model <activity> [--for <id>]` from an interactive agy session (no `ZN_DISPATCH`): when the activity's model is the session's, the line as today; when agy delivers it on another of its models, exit 0, the line for that model and a field that says so (for example `session=<id> run=dispatch`); when no agy model delivers it, exit 1 and the waiting line. An alias the same way.
- `work next`, `./zn model --can` and the registration's `--can` list every activity agy delivers on any of its models, and `models.waiting` names agy plain.
- Quote in the Design the exact sentences for AGENTS.md and z-work: the field the agent reads, the dispatch line per activity, that it runs in the background while the session polls `./zn dispatch status <id>`, and what the session does when the step ends with `questions.md` or has no agent credential.
- Cases: a mismatch (exit 0 and the field), a match (no field), an undeliverable activity (exit 1), `--can`, and `work.decide` with an agy capability handing a review to a session on a writer's model. Name the tooling specs that change in the Regression guard.
- If the filter has to stay, the wait the Problem asks to remove stays with it: that is the user's decision, not the designer's.
Erred: z-design
Upstream: z-idea

### F2 [high] `commit --phase code-review` is guarded as `final-review`, but the lead records the dispatched review and its own answers under that phase
Where: Behaviour 5 (`commit-code-review` records `final-review`), Edge cases ("`code-review` is the one final review"), `acceptance/modelguard.spec.luau:47`; `z-nile/skills/zz-execute/SKILL.md:74` and `:80`; `z-nile/engine/dispatcher.luau:544`; `z-nile/engine/work.luau:1909-1915`.
Evidence: zz-execute Phase 4 step 3: when the reviewer finishes, the author commits its file with `./zn commit -m "R0010: final-review-NNN" --phase code-review --model <reviewer model>`, and the dispatcher prints that exact line (`dispatcher.luau:544`). Step 5: each fix of the answer is "pushed by `./zn commit --phase code-review`", and the answer runs on the writer's model (`work.activityOf` maps an answered review to `code`). An agy lead on `gemini-4-hydrogen-high` builds a normal raft, hands the review to `./zn dispatch zz-review R0001 --mode final --cli agy` as AC7 tells it, then runs the printed commit line. The guard compares its transcript model with `final-review`'s `gemini-4-argon-high` and refuses, telling it to run the dispatch it has just run. In the decided lineup no writer id is a review id (flash-high, hydrogen-high, hydrogen-xhigh against neon-high, argon-high, carbon-high), so every agy raft stops at its first review commit, and again at every fix commit.
Critique: one phase records three activities: the reviewer's file, the answer with its fixes, and the trace. The tempting fix is to map the key to `code`; then a session that wrote the review itself on a writer's model passes.
Consequences: the activity has to come from what the commit records, and a review file a dispatched step wrote must be told from one the session wrote itself. `--model` on that commit is then no longer "untouched" for agy: it is the evidence.
Recommendation: decide by content. A `code-review` commit that adds a `final-review-NNN.md` records `final-review`: it passes when the session's transcript model is that activity's model, or when the dispatcher's own record of that round names that model and `--model` equals it (say in the Design where `guardModel` reads that record: the state under `.cache/dispatch/<R>/`, or the row the dispatcher appended to the measure buffer). Any other `code-review` commit records `final-answer`, the model `./zn model final-answer --for <R>` prints. Give `modelguard.ACTIVITY` those two keys. Cases, each through `./zn commit` in a fixture (F4): a lead on the writer's model commits a dispatched review (runs); the same with no dispatch record (refused, with the dispatch line); it commits a refute file or a fix (runs); a session on the review model commits a fix (refused).
Erred: z-design
Upstream: z-idea

### F3 [high] The guard resolves for another item and activity than the one the session was told to ask about
Where: Behaviour 5, last sentence ("the item is the issue for `status`, the raft for `commit`, `finish` (its layer's raft) and `done`"), `modelguard.ACTIVITY`; `z-nile/skills/zz-execute/SKILL.md:34`; `z-nile/skills/zz-rules/SKILL.md:206`, `z-nile/skills/z-raft/SKILL.md:47`; `acceptance/modelguard.spec.luau:61-69`.
Evidence:
- A layer. zz-execute Phase 2 step 3 says "run `./zn model code --for <issue>`", so the level is the ticket's own risk. The guard takes the raft's level, its highest member's. In a raft of an easy and a risky ticket, the easy layer is built on `gemini-3.8-flash-high` as told, and `./zn commit` and `./zn finish <easy>` refuse that session because they expect `gemini-4-hydrogen-xhigh`.
- `status` on a raft. `./zn status <R-id> preparing` claims a draft raft and `./zn status <R-id> prepared` is z-raft's carried move. Their activity is `raft` (`./zn model raft --for <R-id>`) and their step `z-raft`. The Design maps both keys to `design` and prints `./zn dispatch z-design <R-id> --cli agy`. The two settings are equal in today's table and are separate keys of a table the owner edits.
- The spec's own `finish` case passes `id = "c0010"` and expects `./zn dispatch z-code c0010 --cli agy`: an issue id, where the Design says the raft.
- `status <id> preparing` is judged at the captured risk. z-design then sets `risk:` and may raise it, so `status <id> prepared` is judged at another level than the claim was.
Critique: a session that did what its skill says is refused, and the line it is given names the wrong step. The tempting fix is to change one row of the table.
Consequences: `work.activityOf` and the dispatcher (`dispatcher.luau:1031`) take the raft's level for a build while zz-execute takes the ticket's, so whichever the guard takes, one caller disagrees with it. A level raised between the claim and `prepared` refuses a designer who claimed correctly.
Recommendation: write one table in the Design: command and item kind, the activity, the id `--for` takes, the dispatch step. `commit` (build, deliver) and `finish`: the layer's issue, as zz-execute asks. `done`: the raft. `status` on an issue: `design` and `z-design`; on a raft: `raft` and `z-raft`. Say what a raised `risk:` means at `status prepared`. Record as a guess that `work next` and the dispatcher still take the raft's level for a build. Cases: a mixed-risk raft where the easy layer's session passes `commit` and `finish` and is refused on the risky layer; `status <R> prepared` naming `z-raft`; and correct the id of the `finish` case.
Erred: z-design
Upstream: none

### F4 [high] AC6 never runs a guarded command: a wrong wiring passes and a correct one can fail
Where: `acceptance/modelguard.spec.luau:1-6` and `:134-149`; the Rules rows "every command asks", "only agy is guarded", "a dispatched step skips the guard" and "an unreadable transcript refuses"; Behaviour 5 ("the helper gathers the facts at the edge").
Evidence: the cases call the pure `modelguard.check` with hand-built facts, and the wiring case greps `engine/main.luau` for the text `guardModel("<key>"`. The file's header leaves the rest to "the executor's specs". Each of these passes the sequestered spec:
- `guardModel` called after the claim is published or the commit is made, or inside a comment;
- `modelcmd.envNow` without the two agy variables, so the real command never sees agy and the guard never runs;
- both agy variables added to `SESSION_VARS` (the Design says it "gains the agy pair"): a real agy session has both set, `cliOf` answers the clash, no CLI is named and the guard is skipped. No case calls `cliOf` with both;
- the expected model read from the worktree's `.models.toml`, which a branch can edit (zz-arch rule 7 wants origin/main);
- a failed read turned into "no session and no reason";
- the wrong item or level (F3).
And a correct call, `guardModel("status-" .. to, id)`, fails the grep. One more outcome is undecided: with `ANTIGRAVITY_CONVERSATION_ID` set and a second CLI's variable also set, the Design runs the command unguarded. That reads "anything but agy" as the guard's "no" (zz-arch rule 7).
Critique: the criterion that carries the risk of this risky ticket rests on specs the executor writes and may change. The tempting fix is more facts cases on the pure function.
Consequences: a command spec needs a tracker fixture with an origin, a transcript under `.cache`, and the agy variables and `ZN_CLI` set in each command's own `env`, because the runner clears them.
Recommendation: replace the grep with a fixture spec that runs `./zn status <id> preparing`, `status <id> prepared`, `commit` (each phase), `finish` and `done`:
- a wrong transcript model: a non-zero exit, the Design's line, and nothing changed (the status on origin/main, HEAD, the index, the pushed branch);
- the right model: as today. A claude environment and one with no CLI: as today, byte for byte. `ZN_DISPATCH=1`: runs;
- an unreadable transcript, no origin/main, a models file that does not load: refused, each with its reason;
- the worktree's `.models.toml` edited so the session's model is the expected one: still refused;
- both agy variables set: agy. `ANTIGRAVITY_CONVERSATION_ID` with another CLI's variable and no `ZN_CLI`: write the rule (refuse with the clash line) and pin it;
- `status <id> new`: not guarded.
Then one Rules row and one mutant per call site and per fact.
Lesson: zz-test/pin-call-site-arguments
Erred: zz-test
Upstream: z-design

### F5 [high] Two sequestered AC1 cases cannot pass: the spec's models fixture is a legacy walk
Where: `acceptance/agy-session.spec.luau:47-61` (`layers()`), `:146-166` and `:168-183`; Unknowns ("No prototype was built").
Evidence: `layers()` parses a file with `[clis.agy]` and no `[activities]`. I ran today's engine on that exact text under `./zn run`: `models.config` gives `legacy=true`, `models.modelsOf(layers, "agy")` is empty, `needsSession` is false and `canList(layers, "agy", "gemini-4-hydrogen-high")` has no entry. So `sessionModel` returns nil at its first line where the case wants `gemini-4-hydrogen-high`; the "is not a model of agy" refusal cannot list `gemini-4-hydrogen-xhigh` from an empty table while the same table accepts hydrogen-high and carbon-high; and `canFor` cannot give `#can > 0`. The executor may not edit the file.
Critique: the tempting fix on the executor's side is to make `sessionModel` read `[clis.agy]` raw until the cases pass, which is a second definition of "the table's models".
Consequences: none beyond the fixture.
Recommendation: give the fixture the root file's `[activities.*]` tables and an `xlight`. Then build a scratch prototype (the reader, `sessionModel`, `SESSION_READ`) and run every sequestered case on it: green for the design, red for each row's mutant, rows marked `run`. Rerun `./zn promote-check f0459` after the edit.
Lesson: z-design/prove-specs-pass-on-a-prototype
Erred: z-design
Upstream: none

### F6 [high] A dispatched step inherits the dispatching agy session's conversation, and the Design reads "the env's conversation" for spend rows with no rule for whose it is
Where: Interfaces ("agy added to `sessionread.span` and `sessionread.running` (via the env's conversation)"), E6; `z-nile/engine/main.luau:4383-4400` (`finish`) and `:5669` (`done`); `z-nile/engine/dispatcher.luau:1205-1230`.
Evidence: this review is such a step. Its environment holds `ZN_DISPATCH=1`, `ZN_CLI=claude`, `CLAUDE_CODE_SESSION_ID`, and also `ANTIGRAVITY_CONVERSATION_ID=723a6605-...`, `ANTIGRAVITY_APP_DATA_DIR`, `ANTIGRAVITY_LS_ADDRESS` and a CSRF token: the designer's interactive session. The step's environment is the dispatcher's own plus what it adds. That transcript's last model is `gemini-4-neon-medium`, over 396 model steps. `finish` writes `reading.model` and `reading.tokens` of `sessionread.running()` on the layer's build row. With agy read "via the env's conversation", a `z-code` step started by AC7's own line records the dispatching session's model and its whole day of tokens on the layer, unless headless agy replaces the variables. E6 asks only whether the variable is "set", and its fallback covers only "unset". Build rows are what `reviewrec.spendWriters` reads for `same-model`. No case covers `running` or `span` for agy at all: AC1's "its tokens are input + output of those steps" is pinned on the pure function only.
Critique: the tempting fix is to skip agy in `running` when `ZN_DISPATCH` is set.
Consequences: a claude session started from an agy shell (`ZN_CLI=claude`) has the same problem with no `ZN_DISPATCH`. And a nested `agy -p` that inherits `ANTIGRAVITY_LS_ADDRESS` may attach to its parent: unknown.
Recommendation:
- The rule: agy's transcript is read only when `modelcmd.cliOf(nil, env)` answers agy and the command is not a dispatched step (the dispatcher writes a step's row from the adapter's count).
- The dispatcher removes every CLI's session variables (the `SESSION_VARS` names and `ANTIGRAVITY_APP_DATA_DIR`) from a step's environment, so a step sees only what its own CLI sets; name them beside `fence.STEP_HANDLED`.
- `sessionread.running` and `span` take the environment as an argument, as `agyModel(env)` does, so cases can pin: agy alone (the transcript's model and tokens), agy with `ZN_DISPATCH` (no agy part), agy with `ZN_CLI=claude` (no agy part). One dispatcher case with the fake CLI: the step's environment carries no conversation.
- Run E6 in prep, from inside an interactive agy session, with the question "which conversation do the two variables name inside `agy -p`: its own, its parent's or none", and a fallback for each answer.
Lesson: z-design/live-defaults-checked-in-their-session
Erred: z-design
Upstream: none

### F7 [medium] No case follows the refusal's dispatch line to a pass, and the Design does not say what becomes of the refused session's work
Where: Usability; Behaviour 5; OC1.
Evidence: four of the five commands are refused after the work exists: a design drafted in the prep worktree (`status prepared`), a layer's changes (`commit`, `finish`). The line to paste starts a step in that same worktree (zz-rules, Running a model step). The Design does not say whether that step adopts the uncommitted work and files it under its own model, which is the false record the guard exists to stop, or redoes it, or refuses a tree that is not clean. `status prepared` is refused while the issue is `preparing` under this checkout's claim, and nothing shows that `./zn dispatch z-design <id>` gets past that claim.
Critique: the refusal is the feature's whole user interface, and its way out is untested.
Consequences: if the step may adopt the work, the guard only renames the author. If it may not, the person has to be told to set the work aside first.
Recommendation: say per command, in the refusal's own text, what the person does with the work. Add one case per command that does only what the refusal says (the printed line, with the fake agy) and reaches a pass. OC1 then observes one real run of it.
Lesson: z-design/refusals-name-a-way-out-that-works
Erred: z-design
Upstream: none

### F8 [medium] After `/model` the daemon refuses the worker, while the Design says `/model` mid-session "just works"
Where: Usability; The split; guess G3; `z-nile/go/internal/live/ops.go:319-326`; `z-nile/engine/workerlive.luau:404-409`.
Evidence: a registration is refused when the same process names another model: "a session's model is fixed when it registers; ask the person to start a new terminal with ZN_MODEL set to X". `work next` then says the session "is not registered as a worker, and is handed nothing". The Design keeps the rule, takes the variable out of the text and gives no new text. So after a `/model` the guard and `./zn model` accept the new model and `work next` hands the session nothing. Edge cases does not list it.
Critique: the tempting fix is to delete the variable's name from the message, which leaves a refusal with no way out.
Consequences: the Go test checks only that the registration is refused, so any wording passes it.
Recommendation: add the edge case. Write the exact refusal with a way out that works without a variable (switch back with `/model <the registered id>`, or start a new agy terminal on the new one), pin its words in `live_test.go`, and correct the Usability sentence. Lifting the lock for a model the engine read is the other answer; it changes the worker's `--can` under a held claim, so it needs its own rule and a guess.
Lesson: z-design/refusals-name-a-way-out-that-works
Erred: z-design
Upstream: none

### F9 [medium] Prepared tickets build on the variable's name, and AC2's permanent scan cannot land beside them
Where: Regression guard (it names c0175 only); AC2; `z-nile/.tracker/issues/c0325/c0325.md:56` and `:116`, c0325's `acceptance/dispatch-env.spec.luau`; c0251's `acceptance/dispatch-pool.spec.luau:684`; c0253's `acceptance/pure.spec.luau:97-112`; c0254's `acceptance/pure.spec.luau:325`.
Evidence: c0325 (prepared, `design: ready`) makes the dispatcher set the variable for each attempt ("`ZN_MODEL` (env the dispatcher sets)" is in its public surface), and makes `spend` and `commit` default from it; two of its specs pin that. The specs of c0251, c0253 and c0254 use it, and c0175 depends on c0251 and c0325. When one of them lands, its engine code and its promoted specs are tracked files under `z-nile/` that name the variable, and f0459's promoted `no-session-model-var.spec` goes red in a file nobody may edit. If c0325 lands first, AC2 can pass only by removing c0325's behaviour, which overrides c0325's promoted spec, and `Overrides: none` is then false.
Critique: the captured non-goal leaves those folders unedited. It does not settle which of two designs owns the name.
Consequences: f0459 cannot rewrite another ticket's design, so the owner has to see the conflict before either is rafted.
Recommendation: name c0325, c0251, c0253 and c0254 in the Regression guard beside c0175, each with what it does with the variable and what must happen before it is rafted (a re-prep that carries the attempt's model another way), and the landing order this ticket assumes. Record it as a guess the owner reads at approval, and name each ticket this prep cannot edit. Rerun `git worktree list` for a prep of any of them in flight.
Lesson: z-design/quote-other-preps-before-promising
Erred: z-design
Upstream: z-idea

### F10 [medium] Two tooling specs the change turns red are not named
Where: Touched modules, Affected specs, Regression guard; `z-nile/tests/tooling/models-activities.spec.luau:140-151` and `:836-841`; `z-nile/tests/tooling/models-skills.spec.luau:62`, `:80` and `:85`.
Evidence: `models-activities.spec` reads the root `.models.toml` and expects agy's `gemini-4-neon-medium`, `gemini-4-argon-medium` and `gemini-4-carbon-medium`, and asserts that `adapters.get("agy-cli")` throws "no adapter for runtime agy-cli". `models-skills.spec` pins the sentences AC7 rewrites: AGENTS.md's "a CLI with no subagent mechanism runs it in the session, and only when the line's model is the session's own" and z-work's "When it exits 1, or the model is not yours, don't do it: print the "waiting for a worker with ..." line". The Design lists six tooling specs as the ones that name agy or the variable.
Critique: an executor who keeps `models-skills.spec` green keeps a sentence that says the opposite of AC7.
Consequences: none.
Recommendation: add both to Touched modules and the Regression guard, with the cases that change and how. Paste the search that made the list (`grep -rlE 'agy|gemini|ZN_' z-nile/tests/tooling`) and say for each hit why it is edited or left.
Erred: z-design
Upstream: none

### F11 [medium] AC7's cases pass for documents that do not say it, and leave the stale text standing
Where: `acceptance/delegation-docs.spec.luau`; Behaviour 6.
Evidence: two assertions pass on today's files: `agy-cli` in zz-rules and "waiting for a worker with" in z-work. `gemini-4-hydrogen-xhigh` in `.models.toml` is met by the table's own line, not by the "comment [that] states the lineup". The others are single words (`transcript`, `status preparing`, `modelguard`): AGENTS.md could say "never run `./zn dispatch <step> <id> --cli agy`" and pass. Nothing fails while these stay: `zz-rules/SKILL.md:186` "agy has no adapter yet, so `./zn dispatch` stops with `no adapter for runtime agy-cli`" and "agy writes with Gemini 4 Neon and reviews with Gemini 4 Argon"; `.models.toml:126-132` "runs every Gemini model at medium effort" and "`gemini-4-carbon-medium`". The Design paraphrases the sentences and quotes none.
Critique: the tempting fix is a longer list of words to grep for.
Consequences: the quoted sentences must also fit the promoted docs specs that read these files (`grep -rlF AGENTS.md tests/acceptance` lists 22 files, zz-rules 24). c0117's `docs.spec` pins "`claude-cli`, `grok-cli` and `cursor-cli`" inside the sentence that changes.
Recommendation: quote in the Design the exact sentences for AGENTS.md, z-work step 3, zz-rules and the `.models.toml` comment. Assert each whole sentence, assert the four stale phrases are gone, and check each new sentence against the promoted docs specs.
Lesson: zz-test/criterion-fails-on-todays-file
Erred: zz-test
Upstream: z-design

### F12 [medium] Rules and mutants: one blanket reason, rules without rows, mutants that survive
Where: Rules and mutants; Unknowns, last bullet.
Evidence: all 20 rows are `reasoned` on one reason, "each names a case ... that fails red today". That is not so: `lineup :: another CLI's aliases are unchanged` passes today (`./zn check f0459` prints "1 passed, 4 failed" for it), and so do the two assertions of F11. Rules the Design states that have no row: the clash and `ZN_CLI` rule of `cliOf`; a `/model` change seen at the next read; a transcript that names no model; `(declared)` kept for kimi and agent; the adapter's session, its tool and subagent steps, its error result, its final total and `--effort` only when set; the fake's four modes; `status new` not guarded; the item per command; the Go text; agy in `span` and `running`. Mutants that survive: both agy variables in `SESSION_VARS` (F4); `./zn model` keeping its own inline resolution, so "the two never differ" is not pinned; an alias of another CLI moved outside the five picks `lineup.spec` samples (only the unsequestered pin spec, edited in the same change, would see it).
Critique: the tempting fix is rows that point at cases that already exist.
Consequences: none.
Recommendation: after F5's prototype, one row per rule above with its mutant run. One case that runs `./zn model` and the guard on the same fixture and compares the two ids. `lineup.spec` compares every answer of the other CLIs with `tests/fixtures/models/models-pin.expected.txt` (the root file with agy's block restored), not five picks.
Lesson: z-design/reasoned-rows-claim-testable-reasons
Erred: z-design
Upstream: none

### F13 [medium] E5 and E6 are cheap and decide the design, and are left to the executor
Where: Unknowns E5 and E6; Implementation step 1.
Evidence: prep ran inside an agy session with `agy` on PATH. E5 is one "say ok" call on the cheapest model; E6 is one command. E5 decides the shape `feed` reads (the spec's lines were recorded from 1.5.7), and E6 decides F6. Neither is planned where AC7 runs the dispatch: inside an interactive agy session, whose shell hands the child `ANTIGRAVITY_LS_ADDRESS` and a CSRF token.
Critique: an unproven stream shape carried into a sequestered spec is found only when the adapter is built around it.
Consequences: a shape that changed since 1.5.7 adds a recorded line and a case to `agy-adapter.spec` now, while the file can still change.
Recommendation: run both in prep under `./zn run --time <s>`, from an interactive agy session; record the stream's lines and the three variables' values; leave for Phase 1 only what costs real quota, and say what.
Lesson: z-design/probe-free-cli-lines-in-prep
Erred: z-design
Upstream: none

### F14 [medium] `guesses.md` says what is no longer true, and judgement calls have no guess
Where: `guesses.md` G1 and G4; the Design's "Scope check" paragraph; `acceptance/no-session-model-var.spec.luau:17-22`.
Evidence: G1 reads "risk of f0459 Chose: normal" and G4 "normal risk, so no design reviewer ran". The frontmatter says `risk: risky` (R0160 was stopped to raise it), and this is its design review. The owner approves from this list. No guess covers: `tests/fixtures/`, `z-nile/vendor/` and `.png` left out of AC2's scan (the capture exempts `.tracker/` and `lessons/` only); `done` recording `code`; the raft's level for a layer (F3); the guard skipped on a clash (F4). The Scope check cites "`Decided with the user (2026-11-27)`" lines, and the Problem holds none.
Critique: an approval read from this list approves a ticket that no longer exists.
Consequences: none.
Recommendation: rewrite G1 and G4 as the rule in force (risky, and a design review is required and ran). Record a guess for each call above. Drop the `Decided with the user` reference, or point it at the capture: only the user's own words make such a line.
Erred: z-design
Upstream: none

### F15 [low] AC2's scan covers less than the capture's list
Where: `acceptance/no-session-model-var.spec.luau:27-28`; `check.sh`, the AC2 label.
Evidence: the case lists `git ls-files z-nile AGENTS.md .models.toml`. The capture names any `zn` command, script, skill `SKILL.md` and README. The root `zn`, `scripts/` (the hooks included), `SETUP.md` and the five other projects' `skills/*/SKILL.md` are outside the scan. None names the variable today, so the case passes either way, and a later mention there is not caught.
Critique: a permanent absence rule is only as wide as its file list.
Consequences: none.
Recommendation: scan every tracked file, less `.tracker/`, `lessons/` and what F14's guess exempts.
Lesson: zz-test/absence-scans-cover-every-form
Erred: zz-test
Upstream: z-design

### F16 [low] The span's edges compare second stamps with millisecond stamps as text
Where: Behaviour 1; `acceptance/agy-session.spec.luau:75-83`.
Evidence: the live transcript writes `created_at` as `2026-11-27T19:30:46Z`. Spans arrive as `...:46.000Z`, and `sessions.inside` compares strings. `Z` sorts after `.`, so a step in the same second as the span's start is counted though it came before it, and a step in the span's last second is dropped. The spec's bounds are minutes away from every step.
Critique: small, and it moves tokens between neighbouring rows.
Consequences: none.
Recommendation: compare through `sessions.unix`, and add a case with a step in the same second as each edge.
Erred: z-design
Upstream: none

Verdict: changes
