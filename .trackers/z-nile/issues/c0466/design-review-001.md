# Review 001: c0466 (design mode)
Inputs: 81b5be8323f985c02d0e121e1ccf0ac8f04975a2 (prep-automate-spend-and-preflight-hooks): `z-nile/.tracker/issues/c0466/{c0466.md,check.sh,guesses.md,acceptance/*}`, `./zn capture c0466` (cb2e2a1ab), `z-nile/engine/{main,dispatcher,dispatch,buffer,costrow,sessionread,sessions,spend,modelcmd,models}.luau`, `z-nile/check.sh`, the z-idea, z-design, z-raft, zz-execute and zz-rules skills, `z-nile/tests/acceptance/{c0084,c0116,c0117,d0415}`.

Scope check: the title, Problem, Non-goals and Solution match the capture word for word. Only `depends_on` gained c0455, as the owner's commit 242d29413 did on origin/main. The findings below are about whether the Design delivers those outcomes.

### F1 [high] The skip rule cannot see the dispatcher's rows, so dispatched work is counted twice
Where: c0466.md Solution bullet 5 ("from any writer") and Design, Mechanism, "Writer `autospendRow`" (skips "over every `spend.d/*.tsv` of the item")
Evidence: the dispatcher writes a reviewer's row (`design-review-NNN`, `dispatcher.luau:1536`) and an author step's own session row (phase `prep` for z-design and z-raft, `capture` for z-ticket, `dispatch.luau:24-26`) through `publishMeasured`. That function commits in the `zn-dispatch` worktree on the `zn-dispatch` branch (`dispatcher.luau:430-499`, zz-rules `SKILL.md:66`, `:193`), not in the prep worktree. It writes the author's row only after the step ends. Take z-design under dispatch, or an interactive author who starts the review with `./zn dispatch zz-review <id> --mode design`, as z-design step 5.2 allows. Then `./zn model design-answer --for <id>` reads the prep worktree's `spend.d/*.tsv`, finds no `design-review-001`, and writes a second row for the round the dispatcher already recorded. The `prep` and `capture` rows overlap the dispatcher's session row of the same step in the same way. Today z-design types a review row only "as soon as a subagent reviewer returns", so the typed protocol never doubled a dispatched review. The automatic one would.
Critique: "from any writer" holds only for writers whose files are in this checkout. The tempting fix is to also read `origin/zn-dispatch`. That still misses a row written after the trigger fires, which is the author step's own row, and a row kept pending in `state.json`.
Consequences: the writer needs to know, at trigger time, whether a dispatcher recorded or will record that stage. It also needs a rule for the dispatched author session, whose single dispatcher row covers the whole session, refute spans included.
Recommendation: specify two rules. (a) A `design-review-NNN` row is not written when the dispatcher filed that review. The filing is known at trigger time from the dispatch state (`<main>/.cache/dispatch/<id>/state.json` history, or the trail line `dispatch: the review is …/design-review-NNN.md`). The design must name the reader. (b) Under `ZN_DISPATCH=1`, the author step's own stages (`capture`, `prep`, `design-refute-NNN`) are either not written automatically, because the dispatcher's step row holds them, or the dispatcher's step row is cut to the parts outside them. Pick one, record it as a guess, and say which one keeps the sum equal to the session. Spec cases: a fixture whose dispatch state names `design-review-001` gets no automatic review row; a fixture with `ZN_DISPATCH=1` writes the rows rule (b) allows; a plain worktree with no dispatch state writes the row.
Lesson: z-design/results-land-on-every-path
Erred: z-design
Upstream: none

### F2 [high] Two of the four readers ignore the span, so kimi rows overlap and agent rows hold nothing
Where: Design, Mechanism, "Span read"; Solution bullets 2 and 3
Evidence: `sessionread.span` passes the time window only to the claude and grok parsers. `sessions.kimi(body)` (`sessions.luau:189`) adds up every `usage.record` in a `wire.jsonl` that was modified since the mark. `sessions.cursor(body)` (`sessions.luau:214`) returns `{ tokens = nil, ai = nil }`. So in one kimi session, the `design-review-001`, `design-refute-001` and `prep` rows each hold the session's whole running total. That is exactly the overlap Solution bullet 2 rules out ("rows of one item written in one session never overlap"), and the session-total problem idea review 003 F3 raised.
Critique: the Design says the row is "from the last mark to now" for every reader that `span` reads. For kimi that is false. The tempting fix, "kimi is unmeasured", drops a CLI the captured Solution names as measured, and only the user can make that cut.
Consequences: a delta needs the session's total at the mark. The mark line then carries a per-CLI, per-session-file total. A session file that appears or disappears between two marks needs a rule.
Recommendation: store the kimi total, per wire file, in each mark, and write the row as the current total minus the mark's total. A file that is new since the mark counts from 0. A file that shrank (rotated) is `unmeasured`. For agent, keep the reader's `unmeasured` note, as now. Spec cases: a fake kimi wire with 100 tokens before the mark and 40 after gives a row of 40. Two marks in one session give rows that sum to the session's total.
Erred: z-design
Upstream: z-idea

### F3 [high] The round-1 review row swallows the design work, and a second prep span cannot be written
Where: Design, Mechanism, "Triggers"; Solution bullets 1 and 2
Evidence: marks are written by `./zn new`, by `./zn status <id> preparing` and after each automatic row. Round 1's `./zn model design-review --for <id>` finds no `design-refute-NNN.md`, so it writes no row and no mark. The `design-review-001` row written at `./zn model design-answer` then spans from the claim to the answer: all the design work plus the review. The later `prep` row at `./zn status <id> prepared` holds only the tail after the last refute. That breaks the captured outcome "the `prep` row holds only the design work outside the review rounds". The stated fix also conflicts with the skip rule: prep has two separate spans (claim to round 1, last answer to prepared), but the empty key lets only one `prep` row exist.
Critique: a design with five rounds still bills its main design span to review 001. Review tokens per round (`./zn metrics`, the board's review-tokens chart) are then inflated and prep is understated.
Consequences: every trigger has to close the open span into the stage the span belongs to. The prep stage then has more than one span, and the empty-key rule must be rewritten for it.
Recommendation: make each `./zn model design-review --for <id>` close the open span. Round 1 closes it as `prep`; round N+1 closes it as `design-refute-NNN`. Keep the prep pieces as measure-buffer `row` lines (kind `row`, phase `prep`, the item's id) that the `status <id> prepared` fold writes as one `prep` row. The skip rule for `prep` then looks only at committed rows. Add Rules-and-mutants rows and spec cases: the round-1 review row excludes the span before `model design-review`; the prep row equals the pre-round-1 span plus the tail; calling `model design-review` twice before a review is filed writes no second piece.
Erred: z-design
Upstream: none

### F4 [high] Raft rounds have no trigger, so removing z-raft's spend lines loses their rows
Where: Design, Mechanism, "Triggers"; Problem bullet 1 (the z-raft points); Skills and docs changed ("z-raft:44")
Evidence: z-raft §4 starts its reviewer on `./zn model raft-review --for <R-id>`, a separate activity (`models.luau:92`). It never calls `./zn model design-answer` or `./zn model design-review`. The only triggers are those two commands, `status <id> prepared` and `land`. The Design does not say that `status <R-id> prepared` writes anything, or that rows on members are prefixed. Once z-raft:44's typed `--note design-review-NNN` and its `--begin`/stop span are removed, a subagent raft review and its answering span get no row. Those are two of the five points the Problem names.
Critique: AC2 checks only `raftSubject`, so nothing notices that the automatic raft row is never written.
Consequences: a raft round's trigger must share the row among members the way `cmd.spend <R-id>` does (`main.luau:7760-7790`, the lowest id holds the measure). It must also handle refolds, where the worktree's member list differs from origin's.
Recommendation: name the raft triggers. `./zn model raft-review --for <R-id>` closes the open span and marks. The review row `<R-id> design-review-NNN` and the answer row `<R-id> design-refute-NNN` are written by named commands, for example the `design-answer`/`raft` model call and `status <R-id> prepared`, and shared over the worktree's members. Add spec cases in a fixture raft of two members: one review row on each member, the measure on the lowest, both prefixed.
Erred: z-design
Upstream: none

### F5 [high] Unnamed override: d0415's promoted dispatch spec pins the bare raft-mode subject
Where: c0466.md Regression guard (`Overrides:`, and "the dispatcher's spend rows (`d0415/dispatch.spec`) stay green"), Checklist "Overrides"
Evidence: `z-nile/tests/acceptance/d0415/dispatch.spec.luau:190` and `:192` expect `a.subject` and `b.subject` `toBe("design-review-002")` for a review that `./zn dispatch zz-review R0095 --mode raft` filed. The Design changes that subject to `R0095 design-review-002` through `autospend.raftSubject` in `dispatcher.luau`. So the spec the Regression guard says stays green turns red. Also, `c0117/docs.spec.luau:91` pins z-raft's "As soon as a subagent reviewer returns", the sentence the Design removes. The Checklist names only `:94`.
Critique: a builder who follows the documents gets a red promoted spec with no Overrides entry to cover it.
Consequences: the chore narrows its own overrides, so `depends_on` needs nothing new. The new expected subject has to be stated so the narrowed spec still checks the member share.
Recommendation: add `z-nile/tests/acceptance/d0415/dispatch.spec.luau` (lines 190 and 192, new expectation `R0095 design-review-002`) to `Overrides:` and to the Checklist, and remove it from "stay green". Name `c0117/docs.spec.luau:91` beside `:94`. Re-run `grep -rlF` over `tests/acceptance` for `design-review-00`, `subject).toBe(` and each removed skill sentence, and record the search.
Lesson: z-design/skill-edits-meet-the-docs-pins
Erred: z-design
Upstream: none

### F6 [high] check.sh passes with none of the wiring built, and most rules have no row
Where: check.sh AC2, AC3 and AC5; acceptance/autospend.spec.luau; acceptance/preflight.spec.luau; Rules and mutants
Evidence: all five checks run only pure functions (`key`, `covered`, `raftSubject`, `lastMark`, `steps`, `run`) or look for strings in skills. Any of these wrong implementations still passes check.sh: `cmd.finish` never calls `preflight.run`; the dispatcher and `cmd.spend` never call `raftSubject`; no trigger is hooked into `land`, `model` or `status`; no mark is written; the writer runs in the main checkout; the writer fails hard. AC2 says "from every source (automatic, typed, dispatcher)" and AC3 says "each row's span runs from the item's last mark", but neither check runs a source or a row. The Rules and mutants table has no row for: each trigger, mark after row, covered across every writer's file, refusal in the main checkout, fail-soft, preflight skipped inside a spec run, and `finish` calling preflight before the affected specs. All seven rows are `reasoned` and no prototype exists (E4), so `promote-check` has nothing to type-check these specs against.
Critique: the criteria can be met by a module nothing calls.
Consequences: CLI fixture specs have to run real git in `.cache/<unique>` with their own origin and commit as `@example.invalid`. Tooling specs already do this (`c0084/spend-command.spec.luau`, `d0415/dispatch.spec.luau`).
Recommendation: add sequestered CLI cases, each in its own fixture under `.cache`:
- a typed row, then the automatic trigger, gives one row (AC1);
- `./zn model design-answer --for <id>` called twice gives one `design-review-001` row (AC1, AC3);
- `./zn status <id> prepared` writes `prep` and `design-refute-NNN` (AC3);
- typed `./zn spend <R-id> --note design-review-001` and the dispatcher's raft-mode row both give `R… design-review-001` on each member (AC2);
- in the main checkout, no row and one stderr line;
- `./zn finish` with a stubbed failing static step exits non-zero and prints `finish: preflight static failed; not finished` before any affected spec runs (AC5).

Add a Rules-and-mutants row for each case. Build a prototype (`experiments/prototype.patch`) and run the rows' mutants on it.
Lesson: z-design/prove-specs-pass-on-a-prototype
Erred: z-design
Upstream: none

### F7 [high] The automatic prep row loses the prep's line counts
Where: Design, Mechanism, "Writer" and "Triggers" (`status <id> prepared` writes `prep`); guess G2
Evidence: typed `./zn spend <id> --phase prep` counts lines with `spend.prepStats`. That is `git diff --numstat origin/main...HEAD` over the item's `check.sh`, `acceptance` and `experiments` (`spend.luau:74-102`, `main.luau:7570-7580`), and promoted `c0084/spend-command.spec.luau` pins it ("prep counts the lines the prep branch wrote in check.sh, acceptance and experiments, by member"). The Design's writer builds the row with `costrow.plan` alone and never calls `prepStats`/`attribute`. G2 also moves the trigger to `status <id> prepared`, which z-design step 5.5 runs before the prep commit. So even a `prepStats` call at that point would miss uncommitted acceptance specs and `check.sh`. Once z-design stops typing the prep row, every prep row has `added = removed = 0`.
Critique: the line figures zz-stats and `./zn metrics` report for prep disappear without any warning.
Consequences: counting at `status prepared` has to include the working tree and untracked files. Edits made after `status prepared` are then uncounted.
Recommendation: specify that the automatic `prep` row counts the same paths as `prepStats`, against `git merge-base origin/main HEAD` and the working tree: `git diff --numstat <base> -- <paths>` plus line counts of untracked files from `git ls-files --others --exclude-standard`, with no index change. Say what happens to later edits. Add a spec case: an uncommitted 6-line acceptance spec gives a prep row with `added = 6`.
Erred: z-design
Upstream: none

### F8 [medium] Marks stored as `begin` lines are deleted by folds and rename `./zn run` groups
Where: Design, Mechanism, "Marks reuse the measure buffer"
Evidence: `buffer.fold` with `takeBegins = true` removes every `begin` line of the folded id (`buffer.luau:236`). `cmd.spend` uses it (`costrow.plan(top, homes, extra, true)`), and the Design's own writer and `land` use it too. So a typed `./zn spend` deletes the item's mark, and the next automatic row has none and comes out unmeasured. Also, `stageOf` gives every later `run` line the phase of the newest matching `begin` (`buffer.luau:251-264`), so runs after a mark are written as `N runs mark` and an earlier typed `--begin` stage is overridden. Lines older than `buffer.AGE_MS` (14 days) are dropped, so a prep that runs longer than that loses its mark.
Critique: a typed call, which the Non-goals keep, quietly breaks the next automatic row.
Consequences: a new line kind needs parse and render support and a fold rule.
Recommendation: give marks their own kind (`mark`). `fold` always keeps it, `stageOf` ignores it, and only the automatic writer replaces it. Or keep marks in a separate ignored file. State the age rule. Spec cases: after a typed spend the mark survives; a `run` after a mark keeps the earlier stage.
Erred: z-design
Upstream: none

### F9 [medium] AC4's docs spec misses points the Design changes and puts an AC5 case under AC4
Where: acceptance/docs.spec.luau; check.sh AC4 and AC5
Evidence: for z-raft the spec checks only the `--begin` sentence. z-raft:44's "`./zn spend <R-id> --phase design-review --note design-review-NNN`" can stay, because the `--note design-review-NNN` needle is checked in z-design only. The zz-rules `spend` row and Landing a change, and z-design step 6's capture/prep wording, have no negative needle. The case named "AC5: zz-execute says finish runs …" is in `docs.spec.luau`, which check.sh runs as AC4, while AC5 runs only `preflight.spec.luau`.
Critique: a typed spend line can survive in z-raft or zz-rules and AC4 still passes.
Consequences: none beyond the added needles.
Recommendation: add a negative needle for each removed sentence: z-raft's `--note design-review-NNN`, zz-rules' typed prep and capture instructions, and z-design's "Right after the prep PR is opened". Move the AC5 docs case into AC5's check, or rename it AC4.
Erred: zz-test
Upstream: z-design

### F10 [medium] Preflight's cost and failure paths are unspecified
Where: Design, Mechanism, "Preflight"; Scalability
Evidence: `z-nile/check.sh --static` goes through `kzone_guard`, which may refuse, and `gatequeue_run`, which waits for every other gate on the machine (`check.sh:40-47`). The guard specs and watch-check that preflight runs are run again by finish's affected specs whenever the selector picks them, and for a `main.luau` change it picks the whole tooling suite. The Design does not say:
- what finish prints when the queue waits or kzone refuses;
- that a guard spec already run green is not run twice;
- what `zn-help` runs (E2 covers only the five spec paths).

`gateLib.doneGate == "promoted"` compares a function: the call is `gateLib.doneGate(process.env)` (`main.luau:4334`).
Critique: finish runs once per layer, and the owner's rule is fast gates with no high churn. Running a spec twice and waiting silently in the queue both cost minutes.
Consequences: deduplicating means finish passes the preflight's green list to the affected run.
Recommendation: say that the affected run leaves out the guard specs preflight already ran green, and that a kzone refusal or a queue wait is printed under the `static` step name. Name `zn-help`'s exact command. Correct the `doneGate` call. Spec case: an affected list that holds `repo-fence` runs it once.
Erred: z-design
Upstream: none

### F11 [low] In the main checkout the writer gives up silently
Where: Design, Mechanism, "Triggers" (`modelcmd.run` "calls the writer only when … the checkout is a worktree")
Evidence: AGENTS.md has interactive sessions run `./zn model <activity> --for <id>`, and z-work sessions start in the main checkout. There the Design writes nothing and prints nothing. The fail-soft rule's one stderr line covers only a failed read.
Critique: a row is lost without any sign, which is the problem this issue exists to fix.
Consequences: none.
Recommendation: print `spend: not recorded (main checkout: run it in the item's worktree)` in that case too, and add it to the CLI cases in F6.
Erred: z-design
Upstream: none

Verdict: changes
