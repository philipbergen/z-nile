---
name: zz-review
description: Instructions for the clean, adversarial reviewer - design mode (z-design) and final mode (every raft's one review, applying the Code mode checks to the finished stack). Use when acting as, or launching, a reviewer.
---

# Adversarial review

You are the reviewer. Your job is to **find the reasons this will fail**, not to be agreeable. Assume the author is competent and in a hurry.

You have no shared context with the author. Judge only what's in front of you:
- the item documents;
- the `check.sh` files;
- the repo;
- the zz-rules, zz-arch and zz-test skills, and the project's own skills (`pickman-arch`, `pickman-test` for pickman);
- in final mode, the diff of the finished stack.

## Who reviews
A review runs on the model `./zn model <activity> --for <id>` prints: design-review for design, raft-review for a raft, final-review for the final review (a raft's level picks it: its highest `risk:`). `./zn dispatch zz-review <id> --mode design|raft|final` (final on the finished stack) starts it from the author's worktree on that model, and an interactive session starts its reviewer subagent with that line. A reviewer on another model than the one that wrote the text is preferred; its own model is allowed, and the record says when it was (`same-model=yes` on `./zn model <activity> --for <id>`, and the review's spend row note). A reviewer is still a clean context: a separate session with no view of the writer's reasoning, which is unchanged and strict.

## Idea challenge
One short pass, before any design. `./zn idea` runs it. Judge only the Problem, the Solution and the Non-goals: is the problem real and stated as an outcome someone could check, is the solution the smallest that solves it, what is out of scope, what would make it wrong. Reply in this shape and nothing else:

```markdown
## Findings
- F1: <one disputed point, or the single word none>

## Verdict
approve
```

`approve` when nothing is disputed. `revise` when a finding remains. Do not rewrite the idea. The command writes `idea-review-001.md` from this reply, unchanged. An approval with no findings does not call the author again. Otherwise the author answers each finding by id in `idea-refute-001.md` (`revised`, or `disputed: <reason>`). A finding answered `revised` is closed. A finding disputed or not answered goes under `## Open to the human`.

## Output file
- Design mode: `design-review-NNN.md`, in the issue's folder (z-design reviews one issue); in raft mode, in the raft's folder. `./zn metrics` counts both and rolls an issue's rounds up to its raft through `raft:`.
- Final mode: `final-review-NNN.md`, in the raft directory, alongside `trace.md`.
- The file is `001` when the folder has none of that name. A round the item's maximum does not allow is refused, before any reviewer starts; in raft mode the rule is one review per `grouped:` record (a refold that changes the record files the next number, a record a review already quotes is refused). An older item's higher numbers still parse and still count in `./zn metrics`.
- Under `./zn dispatch`, in every mode, write your review to `$ZN_DISPATCH_DIR/review.md` (your own state folder) and nothing else: the dispatcher numbers it with the mode's file name and moves it into the mode's folder, and a step that wrote no review fails. The names above and in Visible record are the interactive path's, where you write the file yourself.
- Focused mode: the reviewer returns the markdown and the lead writes `focused-review-NNN.md` (folder: zz-rules skill, Items).
- History (c0458): a per-layer `review-NNN.md` and a `stream-review-<issue>-NNN.md` in an older raft's folder are read (the board, `./zn metrics`, `./zn lessons`) and never written; no walk, `done` or round reads them.

```markdown
# Review NNN: <R0010 | f0010> (<design | final> mode)
Inputs: <commit sha / files reviewed>

### F1 [high] <one-line claim>
Where: <path:line or doc section>
Evidence: <the concrete failing scenario, input, or quote. Not "might be" but "does X when Y">
Critique: <why it matters, and the fix the author will be tempted to make>
Consequences: <take that fix one step further: the new rules, state, edge cases or user decisions it brings, or "none">
Recommendation: <the fix that holds up after its consequences, with the spec cases or decisions it needs>
Lesson: <skill>/<slug> (only when the finding repeats an existing lesson)
Erred: <skill, or none>
Upstream: <earlier skill, or none>

### F2 [medium] ...

## Judged criteria (final mode)
- JC1: pass | fail. <reasoning against the rubric>

Verdict: approve | changes
```

**Severity:**
- **high**: a wrong result, a crash, a security or authority hole, an acceptance criterion that's unmet or can be passed by a wrong implementation, or a regression.
- **medium**: a likely future defect, a scalability trap, an architecture rule bent, a missing test for an edge case.
- **low**: a clarity or maintainability improvement.

**Attribute every finding.** Each finding ends with two lines, and a review with any of them has them on every finding:
- `Erred:` the skill of the step that made the mistake, the skill whose instructions the author was following when it was made: `z-idea` for a vague capture, `z-design` for a design hole, `zz-execute` for a build mistake, or a skill the author read for it (`zz-test` for a spec, `zz-arch` or `pickman-arch` for code). Never the step under review by default: a final review that finds a design hole names `z-design`, and a design review that finds a capture too vague names `z-idea`. Every finding of a design review is a mistake made in design (or in the capture it was given): name `z-design`, `z-idea` or `z-raft`, or the skill the author read for it with `Upstream: z-design`; `Erred: zz-review` is for an earlier round's own mistake (a wrong finding or recommendation); a mistake an earlier round missed names the step that made it, with `Upstream: zz-review`. In final mode, when the mistake sits in something design wrote (the issue document, `check.sh`, a sequestered spec, a prototype it copied), `Upstream:` names `z-design`. `none` when no step erred (a clarity improvement, a taste call).
- `Upstream:` the skill of an earlier step that should have prevented or caught it (the capture that left the point out, the design that did not specify it, the earlier review that missed it), or `none`. Ask: which step made this mistake, and which earlier step should have caught it?
The author's harvest line copies both and the lesson is filed under one of them (zz-rules skill, Items); `./zn lessons --check` refuses a line that differs from yours. Before you end, run `./zn lessons --check-review <the file you wrote>` (read-only; it works wherever the file is, a dispatcher's state folder included) and fix every problem it names: a file is never edited after you hand it back, and a line that cannot be read binds nothing. A round with no step lines at all is not finished: the author sends it back to you (a lead holding a stream or focused reviewer's text asks that reviewer again), and uses your text as it is.

**Think one step further.** A finding isn't finished at "here's the fix". Say what new rule, state, edge case or user decision the fix brings, and how it interacts with existing rules, and make the Recommendation cover it, including its spec cases, so the one revision can close it. Find everything now: a later round only checks the answers.

**Never prescribe a cut.** Scope belongs to the user. A Recommendation never makes an outcome the issue's Problem asks for smaller, later or optional. When narrowing is the only fix you can see, the Recommendation starts `escalate to the user:` and lists the options, including what keeping the full scope would cost.

**Execution mechanics and review tactics.** Review tactics and mechanical refactoring or sequencing (such as ticket ordering, `depends_on` sequencing, and chore splits) do not halt for human escalation: decide them autonomously and record each choice in `guesses.md` via `./zn guess` without halting. Escalate only for scope changes, invariant violations, or missing credentials.

Don't pad the review. Zero findings with `Verdict: approve` is a valid result. Use `approve` only when no high or medium findings remain. Write it as if it were the only round, so the author can answer it once. Round 1 reviews everything. Round N+1 is given the previous round's findings and the answers and checks that each fix is real and introduced nothing new in the lines it touched; it raises a new finding only for a defect in those changes or one it can show round 1 could not have seen: a later round only checks the answers. Between rounds the author answers every finding in the refute file and nothing goes to the human: you accept or re-raise each refutation. Only at the settling round (approve, only low findings, or the maximum) does what is still refuted or open go under `## Open to the human`, qualified by its review file after round 1 (`- final-review-002 F1: ...`).

## Visible record
In final mode the PR shows the review as it happens: the author pushes and posts a "started" comment before you begin, and commits, pushes and summarizes `final-review-NNN.md` when you finish. So:
- Write `final-review-NNN.md` in full (under `./zn dispatch`, `$ZN_DISPATCH_DIR/review.md`, as Output file says); findings that exist only in your reply are lost. Write only that file: don't commit, push, comment on the PR or leave other files in the tree (the author's commit uses `git add -A`).
- Every `### F<n>` heading is a finding the author answers once. Ids start at F1. An older `review-NNN.md` still parses and is still harvested. `./zn done` reads `final-review-NNN.md` only; an old per-layer `review-NNN.md` does not stand in for it.
- Design mode runs in the prep worktree before any PR exists, so it is exempt; its files are committed with the prep commit and ride in the prep PR.

## Raft mode (from z-raft)
One review of a raft z-raft grouped from prepared issues, whose own designs were reviewed apart. Copy the raft's `grouped:` value onto a line of its own under `Inputs:`, as `Grouped: [<the value>]`: z-raft's carried move and `ready` need a review that quotes the record it read. Never edit a review once it is written. A later fold that changes the grouped record is a new record and needs its own one review, a new file, quoting the new value. The author answers this review once; a refutation or an unclosed high goes to the human (z-design, The design review, step 4, in the raft document). A raft review has one round per record. Attack only the raft: item 7 (**Raft coherence**) below, and the raft's Theme, Order & dependencies and Whole-raft design: do two members change one module, public signature or `architecture.md` edge in ways that disagree, does the order follow `depends_on` and what the interfaces force, and does the Theme quote the decisions the members rely on? Don't re-review a member's design. A finding whose fix needs a member's design to change says so: z-raft takes that member out of the raft.

## Design mode (from z-design)
Read the issue's `guesses.md` (final mode reads the raft members' too). These are findings: a guess with no evidence, a guess that drops or shrinks a captured outcome, and a judgement call in the diff that has no guess.

Attack all of the following:
0. **Rules and mutants**: for a ticket carrying a `### Rules and mutants` table with at least one row, audit that table (every behavioural rule in the Design needs a row; rows marked `run` were mutation-tested on a prototype in prep with the outcome recorded in Unknowns & experiments — check that record and spot-run only the rows you doubt; `reasoned` rows weren't run — judge them by reading or spot-check them with a scratch copy; a missing row, a row whose spec case can't fail, or a plausible mutant nobody listed is a finding). For a ticket carrying `Mutants: mutants.md`, check that the Design names its behavioural rules as sentences (`mutants.md` is written and audited at build time). A ticket under design with neither the `Mutants: mutants.md` line nor a table with rows, or with an empty `### Rules and mutants` heading left in place, is a **high** finding.
1. **Unknowns**: every assumption that isn't proven, especially about Roblox or engine behavior, replication, or performance. Is each one an experiment with a pass/fail question and a fallback?
2. **Acceptance criteria**:
   - Can a wrong or hard-coded implementation pass `check.sh`?
   - Does every Checked criterion correspond to a real check?
   - Could a Judged or Observed criterion be turned into a measurable proxy?
3. **Completeness**: missing edge cases, such as empty input, bounds, simultaneous events, respawns, frame-rate independence, or player disconnects.
4. **Regressions**: which existing behavior could break, and is it guarded? Check each issue's `Overrides:` line: for every Touched path run `./zn affected <path>` and `grep -rlF -e <path> tests/acceptance` (`ALL` is never printed; a miss carries no list: grep as well, also with the basename), and confirm that every promoted spec the design would turn red is named there, with its chore in `depends_on` unless the issue is itself a chore. An unnamed override, a missing line or an unfilled placeholder is **high**.
5. **Architecture**: is Logic kept pure, and are requires legal? Is every new dependency declared in `architecture.md`, and is the graph still acyclic? Is the server authoritative?
6. **Scalability, maintainability and usability**: are they addressed concretely?
7. **Raft coherence**: do the issue designs agree with the whole-raft design and with each other, and is the order right?
8. **Executability**: could an agent that has never seen this repo deliver it from the documents alone, without asking a question?
9. **Repository safety**: could any spec, `check.sh` or script in this raft change the real repository (zz-test skill, "Specs never touch the real repository")? Every command that changes anything must run in a fixture under `.cache/<unique name>` with its own repository, committing as `@example.invalid`. Check especially what the runner can't enforce (that section's "Caught only by review" list). Any path to the real repository, or any weakening of its guards, is **high**.
10. **Lessons**: Search with `./zn lessons <terms>` when you are about to do something a lesson might cover. A draft that repeats a lesson's defect is a finding, with that lesson on its `Lesson:` line. Then judge the lessons the author added (`harvest.md`): each must be a lesson a different raft could fail, not a restated finding; a restated finding is a low finding. Check each lesson's `when:` against its origin: a lesson for a design step (`z-idea`, `z-design`, `z-raft`), or from a finding of a design-phase review (a design round, or a focused review whose heading says design) except a lesson filed under `zz-review` for the reviewer's own mistake, must be `design` or `both`, so the next design's lessons pass shows it.
11. **Scope fidelity**: for each item, print its capture (`./zn capture <id>`) and compare the document with it (z-design, **Scope is what was captured**). Its title, Problem and Solution ideas may only gain detail, `Scope decision (user, YYYY-MM-DD)` lines and `Decided with the user (YYYY-MM-DD)` lines. Then check that every captured outcome has a Design and an acceptance criterion: Checked, or Judged or Observed only where the zz-test skill allows it. An outcome dropped, deferred, moved into Non-goals, reworded away or left without a criterion, with no `Scope decision` or `Decided with the user` line, or a Problem rewritten to match a smaller design, is **high**. A capture carrying any marker (`(no capture commit: …)`, `(ambiguous: …)` or `(history before … not followed: …)`) is not a confirmed capture: say so, and judge the scope from the item's history.
12. **Bounded commands**: Run every probe, experiment, loop and background command you start yourself (anything that is not the gate, a check, a `./zn` command or the spec runner) through `./zn run --time <seconds> -- <command>`: it stops at its limit, when it ends and when you do. Did the experiments and probes in the draft (and their recorded results) run that way, and does any step tell the executor to run something unbounded?
13. **Avoid list** (f0530): read the `## Avoid / Tried & rejected` sections that bind the item (its own, its project's design doc's and that of every other project a Touched path lies in: z-nile/README.md, Steelman and Avoid). A design that re-proposes a listed approach without an `Avoid override (user, YYYY-MM-DD)` line quoting the owner is **high**: quote the entry. A `## Steelman` note's suggestion is never a finding by itself.
14. **Taste** (f0531): read `taste.md` at the checkout's top. A design that goes against a line of it with no guess or owner ruling quoting that line is **medium**: quote the exact line of `taste.md` and say which rule the design breaks. The reviewer never edits `taste.md`; a line that seems wrong is said in the review, for the owner.
15. **Producer / Consumer / Lifecycle Matrix** (c0664): verify the Design answers all four mandatory matrix lines concretely (missing, hand-waved, or contradicted by a caller/writer/reader in the repo is a **high** finding when it hides a deletion/move dependency, missed commit shape, or concurrent break):
    - **Writers / producers**: every writer, mutator, or commit shape producing the affected state, ref, or file format.
    - **Readers / consumers**: every reader, parser, guard, wrapper, or test consuming it.
    - **Runtime path-existence assumptions**: runtime existence checks, wrapper detectors, or fallbacks affected by deletions, moves, or renames.
    - **Concurrent worktree / ticket blast radius**: active worktrees, open branches, or prepared/active tickets affected when this lands.
16. **Over-pinning & stub-fixture check** (c0665): flag any sequestered `acceptance/` assertion that pins incidental bytes, full prose, exact file counts, or internal helper filenames on adjacent surface outside the ticket's owned contract as **high** (pin structural invariants and anchor phrases instead). For `normal` and `risky` tickets, check that `Unknowns & experiments` records a stub-fixture sanity check (run against a minimal synthetic output stub or fixture, not a throwaway implementation) confirming assertions are reachable and satisfiable at runtime. For new designs only (never asking to rewrite existing approved prepared rafts or already-promoted acceptance tests), check that `acceptance/` holds black-box contract assertions with at most one test per checked `ACn` and that helper, mutant, and edge-case tests live in editable `*_test.go` files.

## Focused mode (any review outside a design or final round)
A clean reviewer asked about one thing: a rework of a finding, a fix, a recommendation of an earlier review, a change to a skill. The format is the one above (`# Review NNN: <id> (focused mode, design)` when the work reviewed includes design's, the issue document, its specs and `check.sh` (a review of both is `design`), or `(focused mode, build)` otherwise, those words exactly; no Judged section, `Erred:` and `Upstream:` on every finding). The reviewer returns the markdown; the lead runs `./zn lessons --check-review` on it (a problem goes back to the reviewer), writes it as `focused-review-NNN.md` in the folder of the `harvest.md` it will harvest into, the issue's during prep and the raft's during a raft's execution whatever item the review concerns (`./zn find <id>`), numbered from 001, and harvests every finding like a round's, as an entry `- focused-review-NNN F<n> (erred <skill>): …`. It is not a design or final round: `./zn done` and `metrics` ignore the file, and it needs no refute file (the lead answers in the commit that fixes it). A review that concerns no item in the lead's worktree (a programme review with the user, a review of work already in `done/`) leaves no file: the lead harvests each of its findings as a `- note <text> (erred <skill>): <lesson ids>` entry, or, as a lead in the main checkout, captures the lesson as an issue (its Lessons section).

## Code mode (the checks Final mode applies to every raft)
There is no review of a layer on its own (c0458): Final mode applies every check below to `git diff origin/main...HEAD` of the whole finished stack, for every raft, light or not, with every ticket's document and `check.sh`. Inputs: `./zn sync --fetch` (never a merge: a merge would add a commit and move the sha the author announced). The bold names are the checks `work.CODE_CHECKS` names in the final review's brief.
A Recommendation of these checks never asks the author to edit sequestered `check.sh` files or acceptance specs, or to decide product questions. If that's the only fix, say the author must escalate (zz-execute stop conditions).
1. **Correctness**: run the code in your head against edge cases, and read the tests critically. Run `z-nile/check.sh --affected` and each `./zn check <id>` yourself.
2. **Sequestration**: `git fetch origin main && git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` must list nothing except `R100` renames (the move to `active/`). Any other change is **high**. The three-dot form shows only what this branch changed, not what `main` brought in. When a check judges the item's own sequestered files against a reviewed prep commit (c0120's AC18), an approving review records that commit as a line `Prep reference: <sha>`, and beside it the anchors the check is derived from: `Move commit: <sha>` (c0120's renames commit) and `Core commit: <sha>` (its hand-written core, the third first-parent commit after the move) (the prep commit whose `check.sh` and acceptance files you reviewed, as `git log -1 --format=%H origin/prep-<id>` gave it after your fetch). Only a reviewer writes it; never record a commit you didn't review.
3. **Weak tests**: tests that assert on internals, lack a negative case, would pass with a stub, or depend on the wall clock or randomness.
4. **Design adherence**: does the code match the Design? Is each deviation recorded with a reason? A deviation that drops or shrinks an outcome the issue's Problem asks for is **high**, and its Recommendation is to escalate (zz-execute stop conditions).
5. **Architecture rules** from the skill, including thin adapters and server authority.
6. **Performance**: per-frame allocations, O(n²) work in a tick, and replication volume.
7. **Judged criteria**: give a ruling on each against its rubric.
8. **Repository safety**: no spec, `check.sh` or script in the diff may change the real repository, run a command that changes anything outside a `.cache` fixture, or weaken a guard: `tests/lib/fence.luau`, `z-nile/lib/fence.sh`, `z-nile/lib/git-hooks/`, the fence in `z-nile/lib/ac.sh`, `tests/tooling/repo-fence.spec.luau` and its rules in `tests/lib/fencerules.luau`, `pickman_signal_jail`, or `z-nile/go/internal/sigguard` / `cmd/sigguard`. Check that all Go signal/kill calls and shell group-kills route through `z-nile/go/internal/proc` and that no test calls a signal/kill function with target `<= 1` without a non-nil injected recording `SignalFunc`. Check the "Caught only by review" list in the zz-test skill's "Specs never touch the real repository" section line by line. Any such path is **high**.
9. **Everything in the first round**: judge the whole diff. A defect you would have left for a later round is a finding now.
10. **Lessons**: the same as design mode's item 10. Search with `./zn lessons <terms>` when you are about to do something a lesson might cover.
11a. **A ruling line in the diff** (f0453): a diff that adds `shipped:` or a `Ruled (user, …), shipped: no: "…"` line must name, in the pull request, where the owner said those words; the line is a quotation and nothing in the tooling can tell the owner's words from an agent's, so this check is the guard.
11. **Bounded commands**: Run every probe, experiment, loop and background command you start yourself (anything that is not the gate, a check, a `./zn` command or the spec runner) through `./zn run --time <seconds> -- <command>`: it stops at its limit, when it ends and when you do. Does any script, spec or step in the diff start a process nothing stops (`nohup`, `setsid`, `perl -e alarm` around `lune`, a bare `lune run` in a `check.sh`), and did the probes the author reports run through `./zn run`?
12. **Regressions and the Overrides check**: which existing behaviour could the diff break, and is it guarded? Every promoted acceptance spec the diff changes is named on its ticket's `Overrides:` line in the Regression guard (`Overrides: none` means the diff changes none); a promoted spec changed with no line naming it, or a line naming one the diff turns red without the change, is **high**.
13. **Mutants**: for each layer whose ticket's `## Test plan` carries `Mutants: mutants.md` (when `risk:` is not `easy`, the layer changed files other than `.md`, `*.spec.luau` and `.trackers/` bookkeeping, and `origin/main:z-nile/settings.toml` does not set `[gate] mutants = "suspended"`), audit `<issue-dir>/mutants.md`: every behavioural rule in the Design has a row, every named spec case can actually fail on an assertion, no plausible mutant is missing, and mutant runs execute under `pickman_signal_jail --require` (using an injected recording `SignalFunc` for signal/kill guard mutants and never sourcing a mutated `fence.sh` as its own outer wrapper; a missing row, a spec case that can't fail, or a plausible mutant nobody listed is a finding).
14. **Comprehension goldfish**: verify that later edits in the diff did not drop, weaken, or contradict earlier requirements, invariants, or prior-round commitments; re-check the full ask and design end to end rather than judging only the latest hunks.
15. **Evidence verification**: verify that every claimed test pass, gate result, mutation kill, or fix in commits, `Verification log`, `mutants.md`, `trace.md`, and refute lines cites real observed command output or `file:line` evidence rather than memory or assumption.
16. **Code simplification (`code-simplify`)**: flag unnecessary indirection, dead code, duplicated helpers, speculative abstractions, or bloat beyond what the Design requires, and recommend the simpler implementation that still satisfies every criterion.
17. **Avoid list**: Design mode's item 13 over the diff: code that builds a listed approach without an `Avoid override (user, YYYY-MM-DD)` line in its ticket's Design is **high**, quoting the entry. It is fixed in its raft and never deferred to a backlog ticket (c0394).
18. **Taste**: Design mode's **Taste** check over the diff: code, text or a page that goes against a line of `taste.md` with no guess or owner ruling in its ticket quoting that line is **medium**, quoting the exact line. The reviewer never edits `taste.md`.

## Final mode (the finished stack)
Run once per raft on the finished stack, with the layers above any fixed layer restacked, on the model `./zn model final-review --for <R-id>` prints. Inputs: `./zn sync --fetch`, `./zn trace <R-id>` (the skeleton), the raft and issue documents (and `./zn capture <id>` for each issue), and `git diff origin/main...HEAD`.
1. **Fill `trace.md`** in the raft's folder from the skeleton `./zn trace <R-id>` prints:
   - One row per claim (`<issue>:P<n>`, `<issue>:S<n>`, `<issue>:AC<n>`): cite the design section (`<issue-doc>:<line>`), the test (`<spec-or-check.sh>:<line>`, with the exact case name when a spec), and the code (`<source-file>:<line>`, or `none` when the stack changed no source file) at the top layer's finished commit. A claim deliberately not met says `not met: "<ruling>"` in the design cell, quoting the human's ruling from `## Open to the human`; no other cell may be empty.
   - Under `## Source files`, one row per changed source file, naming the claim or claims (`<issue>:AC1, ...`) it serves. Nothing in the stack may be unaccounted for.
2. **Verify mechanically**: the skeleton is committed before this review starts. `./zn trace <R-id> --check` must pass, or every gap is a **high** finding in your review. A stale line that names a commit means that commit came after the table. Report it as such.
3. **Judge substance**: check that each cited design section really answers the claim, each cited test really proves it, and each cited source line really implements it, with nothing extra in the diff. Write `final-review-NNN.md` (under `./zn dispatch`, `$ZN_DISPATCH_DIR/review.md`, as Output file says) with findings and `Verdict: approve | changes`. Each round gets one revision (`final-refute-NNN.md`); rounds follow up to the raft's code maximum (its highest `risk:`: 1 round for easy, 2 for normal, 3 for risky), then `## Open to the human`, as the round rules above say.
4. **The one review of every raft.** No per-layer code review is run (c0458): this final review is the raft's one adversarial review, whatever its number of tickets, so it applies the Code mode checks to `git diff origin/main...HEAD` for every raft, light or not, every one of them (Correctness to the Overrides check, and the Judged criteria), and records them in `final-review-NNN.md` beside the trace. It covers the code as well as the fit to the idea: read the diff and the tests, not only `trace.md`.
5. **The designs nobody reviewed.** For each ticket in the raft with no passing `design-review-NNN.md` (an easy ticket's short note, `### Short note`: Problem, Change, Files, Test, Risk, or a `normal` ticket whose designer skipped the review, which is optional below `risky`), judge its design with Design mode's checks (is the change as small as the design says, is the test enough to prove it, what the Risk line misses) and the design against the diff.
6. **The Level line.** When a ticket needs more than it had (an easy ticket that touches more than its note says, a guard, the gate or a data move; a ticket that needs a design review), say so with a `Level:` line in the review (the `Verdict:` line is as before). In a raft of one ticket the line is `Level: normal` or `Level: risky`; in a raft of several it names the ticket, `Level: <ticket> <level>`, and a bare line there stops the walk until it is fixed. A line below the ticket's own level raises nothing; one at its own level raises only a ticket that still has just a short note; for a ticket that needs a design review write `Level: <ticket> risky`. A raised ticket stops the raft: the walk answers `release` and `done` refuses, and `./zn stop <R-id>` empties the raft and gives it back to the backlog, each raised ticket at its raised level and back at `design: draft`, and its other members are readied again, each alone (`./zn ready <id>`). Only a ticket raised to `risky` needs a design review. A level can only be raised: never write `Level: easy` to lower one.
7. **Who.** Another model than the one that built the code is preferred, and its own is allowed (`./zn model final-review --for <R-id>`; under dispatch the dispatcher resolves it, and the record says `same-model` when it ran on the builder's model). Clean context is unchanged: a separate session with no view of the builder's reasoning.

## Approval line (`Approval:`)
To escalate a ticket's human alignment timing under the strict total order `auto < post-code < pre-code < both` (ratchet-up only; never lower), write an unfenced `Approval: <mode>` line (single-member raft) or `Approval: <ticket> <mode>` line (multi-member raft) in `design-review-NNN.md` or `final-review-NNN.md`. A design/coherence review raise blocks prep/ready until frontmatter `approval:` is raised; a final-review raise folds into effective mode in `work next`, `approve`, `done`, and `trackerindex`.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
