# Review 001: f0461 (design mode)
Inputs: f24effa0e208407c8a3bf689be7a37395342e291 plus the prep worktree's uncommitted `z-nile/.tracker/issues/f0461/` (`f0461.md`, `check.sh`, `guesses.md`, `acceptance/*`); `./zn capture f0461`; `z-nile/engine/{main,light,boundcmd,easy,idea,projects}.luau`; `z-nile/tests/lib/trackerfix.luau`; `z-nile/templates/issue/{doc.md,check.sh}`; `z-nile/skills/z-design/SKILL.md`; the promoted specs under `z-nile/tests/acceptance/`. Ran: `lune run tests/run -- .tracker/issues/f0461/acceptance/status.spec.luau` (from `z-nile/`), `selene` and `stylua --check` on the acceptance folder.

### F1 [high] `Overrides: none` is false: the new `status ... prepared` refusal turns at least nine promoted specs red
Where: f0461.md, Regression guard (`Overrides: none`) and Design, "`./zn status <id> prepared`"
Evidence: Check (c) runs for every ticket, normal or easy, and refuses a ticket with no Regression guard section or with the template's `Overrides: <promoted specs` text. Promoted fixtures build exactly those tickets and then run `status ... prepared` expecting success. `z-nile/tests/acceptance/c0116/issue-design.spec.luau:107` runs `trOk(status, id, prepared)` on an issue made by `new issue`, which renders `z-nile/templates/issue/doc.md` (`main.luau:1283`), whose line 47 is the placeholder: (c) reports the template text and the move is refused. `trackerfix.stub` (`z-nile/tests/lib/trackerfix.luau:503`) writes a document with no Regression guard section at all, so every stub member hits "(c) Regression guard: has no Regression guard section". `grep -rlE '"status",[^}]*"prepared"' z-nile/tests/acceptance` lists `c0116/{recombine,claims,issue-design,compact-record}`, `c0053/{commands-start,commands-claim,commands-prep}`, `f0399/land` and `c0278/readers`. None of them mentions `Overrides` or `Regression guard`. Outside `done/`, the sequestered `c0260/acceptance/claim.spec.luau` and `c0262/acceptance/fixture.spec.luau` do the same, and so does `prep-agents-md-pipeline-only`'s copy of `c0260/claim.spec.luau`. The Regression guard says "the executor fixes the fixture, never the check", but promoted and sequestered specs can't be edited during execution.
Critique: The executor will reach Phase 1 with a red gate and no lawful fix. The tempting fix is to make the refusal skip "fixture-looking" tickets (no Regression guard section, template text). That deletes (c)'s "missing" and "template" outcomes, which the Problem asks for.
Consequences: The z-design override route applies. A chore c narrows each of those specs (their fixtures gain a plain `## Regression guard` / `Overrides: none`). f0461's `Overrides:` names each path and c, and `depends_on` gains c. Changing `trackerfix.stub` (a helper in `tests/lib`, not sequestered) fixes the stub-based fixtures without a chore. But a stub with `Overrides: none` also changes `light.overridesNone`'s answer for every stub ticket, so `light-path`, `easy-path` and every spec asserting a stub ticket is not light must be rerun. The `new issue` fixtures can't be fixed in the helper. Patching the fixture's copy of the template would hide the real refusal. The two unfinished items' sequestered specs need the sending recorded with their preps.
Recommendation: (1) Rerun the search the design names (the grep above, plus a read for status moves built from variables, e.g. `{ "status", R, to }`), over `tests/acceptance`, every `issues/*/acceptance` outside `done/` and every `.worktree/prep-*`, and paste the list into Affected specs. (2) For the stub-based fixtures, add a Regression guard with `Overrides: none` to `trackerfix.stub`, list `z-nile/tests/lib/trackerfix.luau` under Touched modules, and run the stub-reading specs. (3) For the specs that prepare a `new issue` ticket, file the narrowing chore, name each spec and the chore on `Overrides:`, and add the chore to `depends_on`. (4) Send c0260's and c0262's preps the new refusal text and record the sending. Spec case: a fixture ticket from the real template is refused at `prepared` with the (c) template line. That proves the chore's fixture edit is needed, not cosmetic.
Lesson: z-design/quote-other-preps-before-promising
Erred: z-design
Upstream: none

### F2 [high] `status.spec.luau` cannot pass against any implementation: it moves status in the fixture's main checkout
Where: acceptance/status.spec.luau:24-26; check.sh AC6
Evidence: The spec runs `trackerfix.trOk(f, f.main, { "status", "c0001", "preparing" })`. `cmd.status` calls `refuseInMainCheckout("status")` for any move (`main.luau:1951`), and `f.main` is the fixture's main checkout with an origin. Running the spec today fails at that line, before any f0461 code is reached: `status.spec:25: tracker.sh status c0001 preparing failed (1): status must run inside a worktree`. The seed is also already `status: preparing-quiet-copper-falcon` (doc-lib.luau front matter), so the `preparing` step isn't needed. The spec also has no positive control. An implementation whose refusal fires for every ticket and prints any `(a) … AC2 … check-design` text passes the assertions.
Critique: AC6 stays red whatever the executor builds, and the executor may not edit the sequestered spec, so the raft would stop at its first layer. The tempting fix is to drop the `preparing` line and keep `f.main`, but `prepared` is refused there too (c0053/commands-claim.spec.luau:96 pins that).
Consequences: In a worktree the carried move reads the local document. The fixture's `preparing-…` stamp matches `front.status`, so the "claimed by another terminal" refusal (`main.luau:1814`) doesn't fire. `idea.designRefusal` returns nil because doc-lib writes no `idea:` line.
Recommendation: Make a worktree (`local wt = trackerfix.trOk(f, f.main, { "worktree", "f0461-st" })`) and run `status c0001 prepared` there. Assert the refusal's lines (`(a)`, `AC2`, `check-design`), that the local document still says `status: preparing`, and that origin's main sha is unchanged. Add a clean c0002 in the same fixture whose `status c0002 prepared` succeeds and stamps `prepared`. Then run `./zn check f0461` and confirm AC6 fails only for the missing module.
Erred: zz-test
Upstream: z-design

### F3 [high] The captured raft outcome of `status <R-id> prepared` has no criterion and no spec case
Where: f0461.md Solution bullet 6 ("`./zn status <R-id> prepared` checks every member the move stamps … and refuses with the failing member's id"); Acceptance criteria AC6; Test plan `status.spec.luau`
Evidence: AC6 reads "`./zn status <id> prepared` refuses …", and status.spec.luau has one issue-only case. No row of Rules and mutants and no case covers a raft move. The Design asserts it works "because the block runs per target", but that has not been proved. Prepared members skip the carried block (`main.luau:1797` `continue`), so only `preparing` members are checked, and the Design's `{t}: {bad}` puts the member id only on the first of several lines.
Critique: An implementation that adds the refusal only when `t == id`, or only for issue ids (`not store.isRaftId(id)`), passes every check. That is a captured Solution outcome left without a Checked criterion (zz-review item 11).
Consequences: A raft fixture has to pass the raft's own gates first: a grouped record, a coherence review and designs on origin. `c0116/claims.spec.luau:255` shows a setup that reaches `trOk(status R prepared)`. The case must also say what happens to a prepared member that fails the check: the Non-goals say it isn't checked again, and the spec should pin that too.
Recommendation: Extend AC6 to "`./zn status <id> prepared` and `./zn status <R-id> prepared` refuse …, the raft's refusal naming the failing preparing member". Add a status.spec case built on claims.spec's raft setup: one preparing member failing (a), one clean. Assert the move is refused, the output names `c0001`, and nothing is stamped. Add a second case where the failing member is already `prepared` on origin and the move succeeds (the Non-goal). Add a Rules and mutants row for each.
Erred: z-design
Upstream: none

### F4 [high] `command.spec.luau` passes a wrong implementation of the raft and "each problem" outcomes
Where: acceptance/command.spec.luau, cases "check-design prints each problem …" and "a raft id checks each member …"
Evidence: In the raft case only c0001 has a problem, and c0002 is clean. The loop asserts every printed line starts `c0001: `. Three wrong implementations pass it: one that checks only the first member, one that stops after the first failing member, and one that hard-codes the first member's id as the prefix. In the "each problem" case c0001 has exactly one problem, so an implementation that prints only the first problem line passes. Neither case checks the order the Design states (a, b, c, d, then document order; members in the raft's order).
Critique: AC5 is Checked and can be met by an implementation that drops outcomes the Solution names ("checks each member issue and starts every line with that member's id").
Consequences: Seeding a second failing member makes both prefixes and their order observable. A member id missing from the registry should fail like an unknown id, not be skipped silently.
Recommendation: Give c0001 two problems of different kinds, (a) AC2 and (c) template text, and assert both lines with (a) first. Give c0002 its own problem, (a) AC7, and assert lines prefixed `c0001: ` come before lines prefixed `c0002: `. Add a raft whose members are both clean (exit 0, empty stdout), and the usage failure for no id and for an unknown id.
Lesson: zz-test/seed-every-enumerated-case
Erred: zz-test
Upstream: z-design

### F5 [high] The capture's narrowing of the graduation "needs the user's ruling", and the design routes it nowhere
Where: f0461.md Non-goals bullet 1; `## Open to the human` (`none`); guesses.md (G1, G2 only); Decisions relied on ("`Scope decision` is absent")
Evidence: The rough idea (2f17c4737) graduated both `z-design/spec-design-correspondence` and `z-design/experiments-record-their-bounded-command`. The challenged capture keeps one: "This narrows the rough idea, which graduated both lessons, and needs the user's ruling." The design adds no `Scope decision (user, …)` line and no guess, and its open list says `none`. The ticket would therefore reach `prepared` with a narrowing its own capture says only the user can rule on.
Critique: This is scope fidelity (item 11): the narrowing is recorded but unruled. The tempting fix is to write a `Scope decision` line now, which only the user may do.
Consequences: If the user keeps both graduations, `spec-design-correspondence`'s file is deleted while (a) answers none of its three questions (idea review 001 F1). The ledger row would then claim a check that doesn't exist, and docs.spec's assertion that the file stays would flip.
Recommendation: escalate to the user. Record it as a guess (guesses.md G3: "keep `spec-design-correspondence`; graduate only the bounded-command lesson"). The options to put to the user: (1) keep the narrowing, which costs nothing and leaves the lesson for review; (2) graduate both, which costs the review questions and needs docs.spec and AC7 rewritten; (3) widen (a) to cover a mechanical part of that lesson (every check label names its AC's spec file), which costs a new rule, its spec cases and more size. Until the user rules, list it under `## Open to the human`.
Erred: z-design
Upstream: z-idea

### F6 [medium] Check (c) refuses `Overrides:` forms that open tickets and dependencies use
Where: f0461.md Design (c) and `light.overridesOf` ("`paths` are the backticked spans of the value that hold `tests/acceptance/`; `rest` is the value without them")
Evidence: Four forms in the tracker today break the rule:
- An empty `Overrides:` with the paths listed beneath it. Nine documents do this, among them the open `f0421` and `c0250` and the active `c0189`. The value reads as empty, so (c) prints "names no chore id" and checks none of the listed paths.
- A backticked path with a line number. `c0058` writes `` `z-nile/tests/acceptance/c0058/fence.spec.luau:556` ``, and the dependency c0460 names `` `…/c0043/ticket-prep.spec.luau:28` `` and `` `…/c0043/table.spec.luau:11` ``. No such base path exists, so (c) reports it absent.
- A backticked command that holds a path, such as `` `lune run z-nile/affected -- pickman/tests/acceptance/c0155` ``. It is read as a path.
- A promoted spec an unfinished item will create, as c0418's line names `z-nile/tests/acceptance/c0260/record.spec.luau (today …/issues/c0260/acceptance/record.spec.luau)`. It isn't at the base yet.

Unbalanced backticks in prose also pair the wrong spans: the survey's 210 backticked `tests/acceptance/` spans include multi-clause prose.
Critique: Designers will meet false refusals at `prepared` and rewrite correct lines to satisfy the linter, or the executor will loosen (c) to "any span passes".
Consequences: Each extension of the path rule needs its own rule and spec case. The list form also has to follow `overridesNone`'s definition of "list lines that belong to the entry", so the one reader stays one.
Recommendation: Define a path span as a backticked span with no whitespace. Strip a trailing `:<digits>` before the base lookup. Read the list lines that belong to an empty `Overrides:` entry (the lines `overridesNone` already treats as the entry's) as part of its value. Accept an absent `<home>/tests/acceptance/<id>/<file>` when an item `<id>` outside `done/` holds `acceptance/<file>`: the Input gains that list and the adapter reads it with `store`. Add one overrides.spec case per form, and one Rules and mutants row each.
Lesson: z-design/new-rules-migrate-existing-work
Erred: z-design
Upstream: z-idea

### F7 [medium] Several spec cases can't fail, and Design rules have no row or case
Where: acceptance/testplan.spec.luau "table rows and the template comment are not entries"; checks.spec.luau "a comment in the template …"; doc-lib.luau comments; Rules and mutants table
Evidence: The table-row case appends its row to the end of the document, under `### Observed`, outside `## Test plan`. A walker that counts table rows as Test plan entries still passes it. The real hazard is the `### Rules and mutants` table, a level-3 subsection that by the Design's own rule ("ends at the next heading of its level or higher") stays inside `## Test plan`. The comment cases can't fail either. doc-lib's comments hold `ACn` (no digit) and `E1` in the middle of a line, never as a list item, so a walker that doesn't strip comments passes. Rules with no row or case: a heading inside a fenced block; a case-insensitive state (`(Run)`); the `**AC1**:` and `**E1**` forms; a (c) path ending `/` matched as a prefix; "two sections: the first is read"; the problem order a, b, c, d; a missing `check.sh` file read through the adapter; the `origin/main` to `HEAD` fallback. The note that every row is `reasoned` sits under the table, while step 4 asks for the reason in Unknowns & experiments.
Critique: A walker that gets sections, comments or fences wrong passes AC1, AC2 and AC4.
Consequences: Each case needs input that a wrong walker would misread. For example, put `- E9: …` inside `<!-- -->` and inside a fence, and put a `- \`nope.spec.luau\` :: x` row in a `### Rules and mutants` table under `## Test plan`.
Recommendation: Move the table-row case under `## Test plan` inside a `### Rules and mutants` subsection. Add comment and fence cases whose lines are well-formed `- AC9:`, `- E9 (run):` and `` - `nope.spec.luau` :: x `` entries. Add a case and a row for each rule listed. Move the `reasoned` explanation into an `E<n>` entry.
Lesson: z-design/spec-design-correspondence
Erred: z-design
Upstream: none

### F8 [medium] E4 records an observed output while claiming it was not run
Where: f0461.md, Unknowns & experiments E4
Evidence: "E4 (reasoned): Does `promote-check` accept an acceptance folder with a subfolder? No (`copied 0`, a write of a directory)". `copied 0` is an output someone saw, but the state says nothing ran and no command is given. This is the defect of the lesson this ticket graduates, and check (d) as designed passes it because `reasoned` owes no command.
Critique: Either the result is real and has no bounded command, or it is invented. In both cases the adapter's "every file under `item.dir/acceptance` (recursively)" relies on an unproved claim.
Consequences: If it ran, `./zn promote-check f0461` is a `./zn` command and passes (d) as `(run)`.
Recommendation: Rerun it as `(run)` with its command, `./zn promote-check <id>` on a scratch ticket with a subfolder, and record the output. Otherwise mark it `(not run)` and drop the quoted output. Say in the Design whether the adapter's recursion is needed at all.
Lesson: z-design/experiments-record-their-bounded-command
Erred: z-design
Upstream: none

### F9 [medium] The sequestered specs fail the gate's format and lint stages
Where: acceptance/*.luau
Evidence: The gate's format and lint stages read every `.tracker/` (`z-nile/check.sh:287-288`, `z-nile/roots --luau-dirs` lists `z-nile/.tracker`). `stylua --check` reports diffs in all seven Luau files. `selene` reports `command.spec.luau:6:7: error[unused_variable]: fixture is assigned a value, but never used` (`unused_variable = "deny"`).
Critique: The prep PR's gate fails on files no later step may edit. After promotion the same files sit in `z-nile/tests/acceptance/f0461/`, where they are linted too.
Consequences: none
Recommendation: Run `stylua` on the folder, drop the unused `fixture` require, and rerun `stylua --check` and `selene` on it before the next round.
Lesson: z-design/rerun-skipped-checks-after-edits
Erred: zz-test
Upstream: z-design

### F10 [low] The `main.luau` local-limit sentence contradicts its own code
Where: f0461.md Design, "`./zn status <id> prepared`"
Evidence: "`local bad = require("./checkdesigncmd").refusal(localItem)` returns `{t}: {bad}`. `main.luau` is at Luau's local limit, so no new local is added." The code it quotes adds a local.
Critique: The executor can't tell whether the limit means the chunk's top-level locals (where `local bad` inside `setStatus` is fine) or `setStatus`'s own register budget.
Consequences: none
Recommendation: Say which limit is meant, for example "no new top-level local; `bad` lives inside `setStatus`'s block", or write the refusal without a local.
Erred: z-design
Upstream: none

Verdict: changes
