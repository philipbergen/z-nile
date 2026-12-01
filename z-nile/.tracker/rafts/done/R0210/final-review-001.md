# Review 001: R0210 (final mode)
Inputs: HEAD c973f9eb0 (finish commit 48c35e850, built on origin/main 2aeca0180); `git diff origin/main...HEAD`; R0210.md, c0492.md, check.sh, mutants.md, the four acceptance specs, idea-review-001.md, `./zn capture c0492` (f2dac5779, no marker), trace.md (filled by me). Reviewer: claude-opus-5-5; the dispatcher's record names gemini-4-hydrogen-high as the builder.

### F1 [high] `./zn trace R0210 --check` fails: `origin/main` moved while this review ran
Where: z-nile/.tracker/rafts/active/R0210/trace.md:3 (`Commit:`)
Evidence: the review began with origin/main at 2aeca0180, the layer's merge base. Sessions on this machine then moved it to 24c153995 (R0211 landing, the c0495 and c0496 captures, c0495 preparing). On the filled table the check prints `row Commit, commit: table is stale (R0210/1/c0492 is not stacked on the layer below)` and eight `check.sh:<n> did not run green for this stack` lines, which come from that one cause. The stale line names no commit, so nothing was added after the table. In a throwaway clone whose origin/main is pinned at 2aeca0180, the same table prints `ok: R0210`. `./zn work next R0210` now also says `finish c0492`, for the same reason.
Critique: `./zn done` refuses a layer that is not stacked and a stale table. The tempting fix is to change only the `Commit:` line.
Consequences: a restack gives the layer a new finish commit. The trial merge of the two tips is clean, and outside the trackers main changed only `z-nile/next` and `z-nile/tests/tooling/theme-write.spec.luau`, so no cell moves unless a document's lines move.
Recommendation: `./zn restack R0210` (it reruns the layer's check), set trace.md's `Commit:` to the new finish commit, re-read cell line numbers if any cited file changed, commit, and run `./zn trace R0210 --check` until it prints `ok: R0210`. No code change is needed. Do it as the last step before `./zn done`, since another landing repeats this.
Lesson: zz-review/not-stacked-is-main-moving
Erred: none
Upstream: none

### F2 [low] The R3 mutant covers one agy entry, and the AC1 case named "role, fallback" reads neither
Where: z-nile/.tracker/issues/active/c0492/mutants.md, row R3; z-nile/.tracker/issues/active/c0492/acceptance/agy-config.spec.luau:44; c0492.md:54 (Rule R3)
Evidence: R3 covers every other agy entry, every non-agy CLI, activities, roles, fallback and dispatch. Its one mutant is `[clis.agy].light`. The second AC1 case's title says no "role, fallback" entry changes, but it asserts only clis, activities and dispatch, plus no xhigh in roles. I mutated a throwaway clone's `.models.toml` (bounded by `./zn run`): `[roles.idea].model`, `[fallback.kimi].model`, `[fallback.agent].max_calls`, `[roles.idea-challenge].author`, `[roles.idea].max_tokens` and a role's `fallbacks` order. All six leave agy-config green and pin-scope green (pin-scope's engine lines read no legacy role). models-activities (in AC4) or c0117/models (in the affected gate) catches the first four. Only the `max_tokens` and `fallbacks`-order mutants survived both of those specs.
Critique: the diff itself is right: it changes two model values and three comment lines of `.models.toml` and no role or fallback. The gap is in the record and in a title that promises more than it asserts. The sequestered spec cannot be edited here.
Consequences: adding rows is a tracker-only edit. A new pin of legacy role values would freeze a live table (lesson promoted-specs-pin-rules-not-sets), so none is asked for.
Recommendation: add rows to mutants.md for a non-agy CLI entry, an activity entry and a `[fallback.*]` entry, each naming the case that kills it (`agy-config` second case, `models-activities`, `c0117/models`), and say there that the legacy roles' caps and fallback order are unpinned and unchanged by this diff.
Erred: zz-test
Upstream: z-design

### F3 [low] The Existing work list omits f0421, whose draft still plans on the retired ids
Where: c0492.md:38-41 (Existing work)
Evidence: f0421 is a backlog draft. f0421.md:453 and :464 plan agy's review lists as `gemini-4-argon-medium` with `gemini-4-carbon-medium` at ultra, from owner rulings of 2026-11-24 and 2026-11-27, and the f0421-s1b worktree's `.models.toml` holds `gemini-4-argon-high` in a `[catalog]`. `agy models`, run by me today, lists no `gemini-4-argon-*` and no `gemini-3.8-flash-*`. c0492.md does not mention f0421, or the R0143 branch, which also changes the `[clis.agy]` block of `.models.toml`. The in-flight search named only `prep-*` worktrees.
Critique: neither conflicts with this raft: f0421 is a draft and R0143 sits on an old base that c0474 already conflicts with. The next designer of f0421 needs to know the ids are gone.
Consequences: none for this raft's code or checks. No other document or engine file restates the retired ids; the remaining hits are synthetic tables in specs, `live_test.go`'s synthetic strings and the recorded `agy-models.txt` corpus, none of which reads the root table.
Recommendation: one sentence in c0492.md's Existing work naming f0421 (its Argon entries need re-ruling before it is designed) and R0143. It changes no outcome.
Lesson: z-design/new-rules-migrate-existing-work
Erred: z-design
Upstream: none

## Code mode checks
- **Correctness**: the diff matches Rules R1 to R7. Both new ids are offered by the installed agy (`agy models` lists `gemini-4-hydrogen-medium` and `gemini-4-carbon-medium`; the two retired ids are gone). `./zn check c0492` passes 4/4, and `bash R0210/check.sh` passes 3/3 (affected gate, acceptance, promote-check). The regenerated fixture is compared line by line with the root table by `c0474/pin-scope` and `models-pin`.
- **Sequestration**: the diff lists one `A` line, `acceptance/watch.txt`, written by `./zn finish` (its two paths are this layer's two source files); allowed by lesson finish-watch-is-generated. No `check.sh` or spec changed.
- **Weak tests**: the AC2 spec runs the real `./zn model` in a fixture and has a negative case for both retired ids. See F2 for the one title that overstates its assertions.
- **Design adherence**: every edit is in the listed files, and the replaced lines match the Design's line list. No unrecorded deviation, and nothing extra in the diff.
- **Architecture rules**: no engine or Go file changes; specs stay `--!strict` with alias requires.
- **Performance**: none; a configuration value.
- **Judged criteria**: none on the ticket.
- **Repository safety**: no guard, fence or hook touched; the acceptance specs write only under a `.cache` fixture.
- **Everything in the first round**: the whole diff, the tests and the ticket's design were read.
- **Lessons**: there is no harvest.md yet (no finding existed before this review).
- **Ruling line**: no `shipped:` or `Ruled (user, ...)` line is added.
- **Bounded commands**: the diff starts no process; E1 ran through `./zn run`. My probes ran through `./zn run`.
- **Regressions and Overrides**: the four promoted specs the diff edits are the four on the Overrides line, with their changed assertions described. The assertion that `gemini-4-carbon-medium` is absent is replaced by absence of both retired ids, which is right, because carbon-medium is now a chosen id. `same-model=no` still holds for every agy writer/review pair (Hydrogen and Neon write, Neon and Carbon review), pinned by `c0474/agy-lineup`.
- **Mutants**: all seven rows name real cases; I reran R1, R2 and R5 and each turned its case red. See F2.

## Design mode (no design-review-001.md; normal ticket, review optional)
- **Scope**: the document matches the capture; every captured outcome has a criterion, and `xlight` and `review.heavy` are the only values that change. The capture's own "no agy id is xhigh" is true of the diff.
- **Acceptance**: AC1 to AC4 map one to one to check.sh. The Design lists the touched files and is executable from the documents.
- **Guesses**: none recorded; the zz-rules line and the header wording follow from the capture's "header comment and every spec and fixture" and the restated-rules rule.
- No `Level:` raise: a configuration and spec change on a ticket with a full design.

Verdict: changes
