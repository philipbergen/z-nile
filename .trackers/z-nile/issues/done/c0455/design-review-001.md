# Review 001: c0455 (design mode)
Inputs: prep commit 56e1cc376 (c0455.md, check.sh, acceptance/*.spec.luau, experiments/*), origin/main 30f32065f, `./zn capture c0455` (50b89002e), earlier versions of c0455.md (2f17c4737), z-nile/engine/lessons.luau, z-nile/engine/main.luau, z-nile/tests/lib/{engine,trackerfix,loops}.luau, z-nile/tests/meta/bound-every-probe.spec.luau, open items' sequestered specs (c0112, c0291). Ran `./zn check c0455` (2/10 pass: AC9 and AC10 pass today, the rest are red on missing functions, files and doc sentences) and `./zn run --time 120 -- lune run .../prune.luau --dry` (`pruned 231, legacy 170`; the header's `-- --dry` form exits with the usage error).

### F1 [high] The prune deletes a lesson file that a gate spec reads, and the Regression guard does not name it
Where: c0455.md Regression guard, Overrides; Unknowns E5 and E6; `z-nile/tests/meta/bound-every-probe.spec.luau:12`
Evidence: `zz-review/bound-every-probe` is on the prune list (E3, one source: `done/c0192/harvest.md:15`). `tests/meta/bound-every-probe.spec.luau` sets `LESSON = "z-nile/skills/zz-review/lessons/bound-every-probe.md"` and reads it with `fs.readFile`, checks that it repeats the AGENTS.md sentence, and checks that its `**Enforced by**` line names at least 5 files that exist. After the prune commit the read raises, so this gate spec goes red. `z-nile/tests/inputs.tsv:303` also lists the file as an input. E5 cannot have seen this: its prototype ran the staging rule with no prune, and only on the 21 specs that call `lessons`. E6 grepped for prose mentions and filed this spec under "none is read by a check", which is wrong. The second lesson with an `Enforced by` line on the list, `zz-arch/scanning-loops-advance`, is named in the error messages of `z-nile/tests/lib/loops.luau:20,244,249,264` ("is not on loops.ALLOWED (zz-arch/scanning-loops-advance)"). Those messages will send a reader to a lesson that no longer exists.
Critique: an implementation that follows the document breaks the gate at the prune commit, and the executor finds a red spec the design never mentioned. The tempting fix is to add `bound-every-probe.spec` to Overrides and delete its lesson-file checks. That quietly drops the c0181/c0192 rule that an enforced lesson points at its checks.
Consequences: 2 of the repo's 3 lessons with an `Enforced by` line are on the prune list. Each fix choice leaves something behind. Keeping the two files contradicts the capture ("deletes all 231 ... even when the lesson came from a shipped defect"). Deleting them leaves the spec, `inputs.tsv` and `loops.luau`'s messages pointing at a ledger id.
Recommendation: in the Design, Regression guard and Touched modules, name `z-nile/tests/meta/bound-every-probe.spec.luau`, `z-nile/tests/inputs.tsv` and `z-nile/tests/lib/loops.luau`, and say what each becomes. For example, the spec checks the AGENTS.md sentence and the hook, plus the ledger row `zz-review/bound-every-probe` (reason `pruned`) in place of the file, and `loops.luau`'s messages name the rule and not the retired lesson. Record the choice as a guess for the owner: delete these two enforced lessons as the capture says, or ask the owner whether enforced lessons are exempt. Rerun E6 as a grep of every tracked non-`.tracker` file for each pruned id and path, and give its exact command, so that "not read by a check" is true.
Erred: z-design
Upstream: none

### F2 [high] Every no-lessons tracker fixture inherits the real `legacy-lessons.txt`, so its `lessons --check` fails
Where: Design, Architecture ("Two new committed files ... nil in a hand-built tree"); `z-nile/tests/lib/engine.luau:12-24,47,88-99`; Regression guard
Evidence: the fixtures copy the tooling with `engine.PATHSPECS` (`z-nile`, which excludes only `.tracker`, `next` and `compaction.txt`). So the fixture's seed commit gets the real `z-nile/skills/legacy-lessons.txt` and `graduated.tsv`. With `noLessons`, `engine.clearLessons` removes every `lessons/` folder and leaves the two files. In every such fixture, all 170 legacy lines name no lesson file, so `--check` reports 170 `legacy-lessons.txt line N` problems. This affects `c0111/lessons-cli.spec.luau:255-260` ("an empty tree ... checks ok": it expects exactly `lessons: 0 lessons, 0 harvest entries, ok`), `c0115/lessons.spec.luau:142`, `c0136/cli.spec.luau:126-154`, `c0136/renumber-streams.spec.luau:68,127`, and the sequestered `c0291/acceptance/notes-merge.spec.luau:91,168`. The fixtures that keep lessons copy only `z-nile/skills` (`COPIED_SKILLS`), so legacy lines naming `pickman-arch/...` lessons fail there too. The design's planned fix ("the lessons get a second citing item or a line in the tree's `legacy`") only covers hand-built trees. The empty fixture has no seed to change.
Critique: the Overrides list was made from a prototype with no legacy file, so this failure is not on it, and the per-spec fix cannot reach a fixture with a nil seed. The tempting fix is to seed an empty `legacy-lessons.txt` in each listed spec. That misses every other fixture spec, other items' sequestered specs included.
Consequences: the two files are tracker state for `lessons.load` in a folder the harness copies. Removing them from fixtures changes what a fixture spec can rely on: a spec that wants a ledger or legacy list must seed its own. The trackerfix template key (`toolingKey`) must change when the rule changes, or a cached template keeps the old files.
Recommendation: exclude the two files from every fixture unless its seed gives them. Either add `:(exclude)z-nile/skills/graduated.tsv` and `:(exclude)z-nile/skills/legacy-lessons.txt` to `engine.PATHSPECS` and to `engine.copy`, or remove them in the fixture build (`buildAt`) beside `clearLessons`. Name `z-nile/tests/lib/engine.luau` (and `trackerfix.luau` if it changes) in Touched modules. Add a case that a fixture built with no seed has neither file and its `lessons --check` prints `ok`. Then rerun E5 with the real change and fixtures, so the Overrides list is made from the real failures.
Lesson: zz-test/state-files-are-excluded-from-fixtures
Erred: zz-test
Upstream: z-design

### F3 [high] Prepared items' sequestered specs turn red when c0455 lands, and the design never searched them
Where: Design, Checklist answers, Existing work (4) ("the prototype run (E5) shows which promoted specs fail"); `depends_on: [c0458]`
Evidence: E5 ran only promoted specs. Open items' sequestered specs also build trees that the staging rule now refuses. `c0291` (prepared) `acceptance/notes.spec.luau:7-23` has `zz-test/a-lesson` with no `from:` and one citation (`c0010`) and asserts `lessons.check(...) == {}` (lines 116-118). After c0455 each of those gets `zz-test/a-lesson: staging: ...`. `c0112` (prepared) `acceptance/note-ids.spec.luau:10-30` cites three `from:` lessons from the single item R0010 and compares `ledgerProblems(...)` with `""`. After c0455 every one fails staging, because `from:` exempts nothing. `c0291/acceptance/notes-merge.spec.luau` also runs `lessons --check` in a no-lessons fixture (F2). Neither item's specs can be edited once it is executed (they are sequestered). Other open items read lessons too and were not judged: `active/c0275`, `active/c0277` (R0100), `c0139`, `c0180`, `c0258`.
Critique: whichever of c0455 and c0291/c0112 lands second, its executor finds a red sequestered or promoted spec that nothing planned for. The tempting fix is "they re-prep". That is a decision about another item's order and must be recorded where `ready` reads it.
Consequences: if c0455 lands first, c0112 and c0291 go back to design (their specs change), or their designs get the constraint recorded. If they land first, their promoted specs join c0455's Overrides (c0455 is a chore, so it may change them in its own raft), and `depends_on` must carry them.
Recommendation: run a search and name its command: grep every open item's `acceptance/` (not `done/`) on origin/main, and every `.worktree/prep-*`, for `lessons.check`, `lessons.load` and `"lessons", "--check"`. Then run those specs on the prototype (the real change plus the F2 fixture rule). List each one that turns red under Existing work. Choose an order for each and record it: a `depends_on` on c0455 plus Overrides entries for their promoted specs, or the constraint sent to that item's document, with the sending recorded. Put the order to the owner as a guess when it changes another item's schedule.
Lesson: z-design/quote-other-preps-before-promising
Erred: z-design
Upstream: none

### F4 [high] AC10 fails a correct implementation once the raft's own `harvest.md` exists on main
Where: check.sh AC10; Acceptance criteria AC10
Evidence: the check is `git diff --name-only --diff-filter=M origin/main...HEAD | grep -E "(^|/)harvest\.md$" | grep -vE "/c0455/harvest\.md$"`, and it exempts only c0455's own folder. During execution zz-execute harvests every code, stream and focused review into the **raft's** `harvest.md` (zz-execute Phase 4 step 5; zz-review Stream mode). z-raft also harvests a coherence review into the raft's `harvest.md` on main (z-raft SKILL.md:42), and runs that review whenever the raft holds two or more issues. c0455 `depends_on: [c0458]`, and dependencies are stacked into one raft, so this is the likely case. The branch then modifies an existing `rafts/active/R<NNNN>/harvest.md` and AC10 goes red, even though the prune edited no harvest.
Critique: the criterion is meant to say "the prune edits no other item's harvest", but it also catches the protocol's own required edits. The executor cannot edit check.sh. The tempting fix is to also exempt `/rafts/`. That would exempt every raft's harvest, including the 8 pruned citations in backlog or active rafts that the ledger exists to keep untouched.
Consequences: the raft's id is not known at design time, so the check must read it at run time. A check that reads the item's `raft:` line must fail closed when the line is empty. It must also still catch an edit to any other raft's harvest.
Recommendation: exempt exactly c0455's folder and the folder of the raft named on c0455's `raft:` line, read at run time with `./zn find` on that id. Fail when `raft:` is empty during execution, or state that the check runs only on the raft branch. Add `--diff-filter=MD`, so a deleted harvest also fails. Add a check.sh case for each mutant: an edited raft harvest passes, and an edited other-item harvest fails.
Erred: z-design
Upstream: none

### F5 [high] `LEGACY_MAX = 170` is pinned in a sequestered spec, but the prune writes whatever the tree holds on the day it runs
Where: Design, Architecture (`legacy-lessons.txt`, The prune); `acceptance/legacy.spec.luau:29-31`, `live.spec.luau:33`; Solution bullet "lists exactly 170 ids"
Evidence: the prune puts every `from:` lesson, and every no-`from:` lesson with two or more sources all from one item, into the legacy list, "computed from the tree on the day it runs". `legacy.spec` pins `lessons.LEGACY_MAX == 170`, and `check` and `live.spec` fail a longer file. Any lesson that lands before the prune commit with two citations from one item adds a line. That is common: a lesson cited by `design-review-001` and `design-review-002` of the same prep is how 78 of today's lessons got there, and this prep's own harvest of this round and the next can add one. Line 171 makes `--check`, AC2, AC8 and AC9 red. The executor cannot raise the constant without editing the sequestered spec.
Critique: the capture's "exactly 170" is a count at `c530e048b`. The design turned it into a hard cap and also made the prune follow the day's tree, and the two disagree on any day the tree has moved. The tempting fix is to compute the cap from the file. That makes the cap mean nothing.
Consequences: freezing the list means deciding what happens to a newcomer that would have gone into it. Pruning newcomers keeps their citations valid through their ledger rows, but it deletes lessons that the capture did not count. Raising the cap needs a sequestered spec change now, in prep.
Recommendation: commit the 170 ids now as `experiments/legacy-ids.txt` (from E1's tree). Make the prune write exactly those ids. Make it stop, listing the difference, when the day's tree has a candidate not on the list or is missing one. Record a guess for the owner on what newcomers become: (a) pruned with a ledger row, like the 231; (b) the cap raised to the day's count in a re-prep; (c) the executor stops and asks. Add a spec case for the stop, and a row in Rules and mutants ("the prune writes the frozen list": the mutant recomputes it from the day's tree).
Erred: z-design
Upstream: none

### F6 [medium] The prune is not rerunnable: lessons that land after it fail the merge, and a second `--write` erases the ledger
Where: Implementation steps 7 and 8; `experiments/prune.luau:52-56`; Checklist, Existing work (1)
Evidence: step 7 runs the prune once, but other preps keep landing lessons with one citation on main until c0455 merges. After the final rebase, the merge gate's `lessons --check` (AC8, AC9) fails on those lessons. The obvious remedy is to run `--write` again. That replaces the whole `graduated.tsv` with only the rows of the lessons still present (`fs.writeFile("z-nile/skills/graduated.tsv", ...)`), which drops all 231 earlier rows. Every one of the 126 backlog and active citations, and the 105 done ones, then becomes `no lesson`.
Critique: this fails closed, but the steps give the executor no safe recovery, and the obvious one destroys the ledger.
Consequences: an appending prune has to merge with the rows already there. A repeated id must not be written twice (`parseLedger` refuses a repeated id). A lesson already in the ledger must not have a file. The legacy list rules from F5 apply to a second run.
Recommendation: make `--write` add rows to an existing ledger and refuse an id already in it. Make `--dry` print only the newcomers. Add step 7b: after the last rebase before the merge, run `--dry`, and `--write` again when it lists anything. Name the exact bounded command (F11). Add a Rules and mutants row ("a second prune keeps the first prune's rows": the mutant overwrites the file), with a case in a hand-built tree or a `.cache` fixture.
Lesson: z-design/new-rules-migrate-existing-work
Erred: z-design
Upstream: none

### F7 [medium] The message for a wrong `cause:` or `recurs:` is left open, and the two specs need different strings
Where: Design, `lessons.check` (b): "with the specific `cause:`/`recurs:` problem when the key is present but wrong"; `staging.spec.luau:82-85`, `recurs.spec.luau:59-79`
Evidence: `staging.spec` requires the substring `z-design/x: staging` for `cause: defect c0001`, `defect d0099`, `defect` and `d0001`. `recurs.spec` requires `z-design/x: recurs` for every bad `recurs:`. The design sentence can be read two ways: the specific problem replaces the staging message, or it is added to it. Under "replaces", a bad `cause:` gives `z-design/x: cause: ...` and staging.spec fails. Under "added" as one line (`z-design/x: staging: ...; recurs: no entry`), recurs.spec fails, because the line contains `z-design/x: staging` and not `z-design/x: recurs`. Only one implementation passes both specs: a separate `<id>: recurs: ...` line for recurs, and the staging line for cause. Nothing in the document says so.
Critique: an executor who follows the sentence literally has a good chance of turning one sequestered spec red, and then has to reverse-engineer the messages. A prototype run would have shown this (F10).
Consequences: once the messages are fixed, the rule for a lesson that has both a bad key and two citing items must be stated too. A bad `recurs:` on a lesson cited by two items still deserves a problem (a malformed key), or the key is never read again.
Recommendation: state the exact messages. When no way past the rule holds: `<id>: staging: cited by <n> item(s); ...`. In addition, whenever a key is present but invalid, whatever the citations: `<id>: cause: <why>` and `<id>: recurs: <why>` on their own lines. Add a staging case where a bad `cause:` gives both lines, and a recurs case where a malformed `recurs:` on a lesson cited by two items still fails. Add Rules and mutants rows for both.
Lesson: z-design/spec-design-correspondence
Erred: z-design
Upstream: none

### F8 [medium] No check guards the prune's own rules: deleting a `from:` lesson, or a lesson cited by two items, passes everything
Where: Non-goals bullet 2 ("does not ... delete any of the 92 lessons with a `from:` key"); Rules and mutants (only "the prune leaves nothing stranded"); `live.spec.luau`, check.sh
Evidence: consider a prune mutant that tests `#src == 1` before `l.from`, so it deletes the 4 `from:` lessons with one citation and writes their ledger rows. `live.spec` stays green: check is clean, no ledger row has a file, the legacy list names files, and no stranded lesson is left. AC10 stays green: no harvest is edited. The same goes for a prune that deletes a lesson cited by two items and writes its row with both items. The Non-goal that protects the owner's foundational lessons, which the 2026-11-27 capture stated as "Blindly deleting foundational pre-harvest `from:` lessons", and the Solution's "deletes all 231 ... no `from:` key and exactly one harvest citation" have no criterion. The Moves bullet's "the prune is its own commit (only deletions and the two new files)" has no criterion either.
Critique: the prune is the one irreversible step in the issue, and it is judged only by its outcome being self-consistent.
Consequences: the check reads the base tree (`origin/main`'s merge base) read-only. It must allow the newcomers F5 and F6 add, so it compares each deleted file against the base's sources and not against the number 231.
Recommendation: add a Checked criterion with a check.sh line (read-only git, as AC10 is). Every lesson file that `git diff --diff-filter=D origin/main...HEAD` deletes has a ledger row. Its base version (`git show <merge-base>:<path>`) has no `from:` key. It had exactly one source in the base tree (load the base with `git archive` into `.cache/c0455-base` and run `lessons.sources` there). No other lesson file is deleted or modified by the prune commit. Add Rules and mutants rows for "a `from:` lesson is never pruned" and "a two-item lesson is never pruned".
Lesson: z-design/spec-design-correspondence
Erred: z-design
Upstream: none

### F9 [medium] The user's Decided line of 2026-11-27, which the Problem and the Design both cite, is no longer in the document
Where: c0455.md Problem bullet 6 ("the '3-5+ citations' that c0455's Decided line sets"), Design first paragraph ("the user's Decided line on c0455 (graduation at "3-5+ citations" ...)")
Evidence: `git show 2f17c4737:z-nile/.tracker/issues/c0455/c0455.md` holds "Decided with the user (2026-11-27): supersede monolithic `c0181` (`R0074`, size 17,000) with incremental lesson graduation: turn `lessons/` into a bounded staging inbox where one-off findings record `one-off: <reason>` by default, new lesson files are created only for shipped escapes or recurring mistakes (2+ items), and lessons with 3-5+ citations graduate into code or skill checklists via a tombstone ledger." The idea-stage rewrite (50b89002e, the commit `./zn capture` prints) dropped it. The only Decided line now in the document is the 2026-11-28 threshold ruling. A reader or executor cannot find the line the Problem quotes, or the "2+ items" and "shipped escapes" rule the staging test comes from.
Critique: a user's words were removed by an agent's rewrite, and the design leans on them without restoring them. The tempting fix is to paraphrase. A Decided line is a quotation.
Consequences: the restored line also says the work supersedes c0181 (R0074). That is a scope fact the Non-goals and Existing work should state: c0181 is `closed` today, and its sequestered specs read lessons.
Recommendation: restore the 2026-11-27 line verbatim under the Problem. Check every Problem and Design sentence that cites it against its words. Add a Non-goal or Existing work line on c0181's supersession.
Lesson: z-design/never-narrow-captured-scope
Erred: z-idea
Upstream: z-design

### F10 [medium] None of the specs was run on a prototype, though `lessons.luau` exists and every row is `reasoned`
Where: Unknowns, "Mutation check: no prototype of the whole change was built, so every row below is `reasoned`"
Evidence: every new function goes into an existing module (`lessons.luau`, `main.luau`), and E5 shows that a partial prototype was cheap to build. Without a run, F2 (the fixture legacy file), F7 (the message forms) and the F3 search stayed invisible, and `promote-check` has not type-checked the specs against the new exported types (`LedgerRow`, `graduate`'s row shape, `Lesson.cause`/`recurs`, `Tree.ledger`/`legacy`).
Critique: the design's 22 rows are judged only by reading. The defects above are the kind a prototype finds in minutes.
Consequences: a prototype run must be redone after each later change to the specs (F4-F8), and must include the prune on a scratch copy, so that `live.spec` and the fixture specs run on a pruned tree.
Recommendation: build `experiments/prototype.patch` (engine, fixture rule, prune on a scratch worktree). Run all eight specs, `promote-check`, the 21 lesson-reading specs plus `tests/meta/bound-every-probe.spec.luau` and the open items' specs from F3, and each row's mutant. Mark the rows `run` with their outcomes in Unknowns & experiments. This replaces Implementation step 1's "repeat E5" with a recorded result.
Lesson: z-design/prove-specs-pass-on-a-prototype
Erred: z-design
Upstream: none

### F11 [low] The experiments and the prune are not recorded as bounded commands, and the script's own usage line is wrong
Where: Unknowns E1, E3; Implementation step 7; `experiments/prune.luau:2`
Evidence: E1 and E3 give no command. Step 7 says a bare `lune run <issue>/experiments/prune.luau --dry`, which the PreToolUse hook refuses outside `./zn run`. The script's header says `lune run <this file> -- --dry|--write`. Run that way, `process.args[1]` is `--`, and it exits with `usage: prune.luau --dry|--write` (reproduced through `./zn run --time 120`).
Critique: an executor who copies the header fails, and one who copies the step is refused by the hook.
Consequences: none.
Recommendation: write `./zn run --time 120 -- lune run z-nile/.tracker/issues/c0455/experiments/prune.luau --dry` (and `--write`) in step 7, in E1 and E3, and in the script header. Record E1's exact command too.
Lesson: z-design/instructions-runnable-where-they-run
Erred: z-design
Upstream: none

### F12 [low] AGENTS.md restates the old rule ("harvest every review finding into them"), and it is not in Touched modules or `docs.spec`
Where: Touched modules; Checklist, Restated rules; `docs.spec.luau`
Evidence: AGENTS.md says the lessons folders get every review finding: "z-design, z-raft and zz-execute harvest every review finding into them". After this change the default entry writes no lesson. Step 6 only says to "grep" AGENTS.md and `z-nile/README.md`. Neither file is a Touched module, so spend and `affected` miss them, and `docs.spec` pins neither, so a stale AGENTS.md sentence passes.
Critique: AGENTS.md is the first thing every session reads. Leaving the old rule there undoes the one-off default in practice.
Consequences: AGENTS.md is read by `tests/meta/bound-every-probe.spec.luau` (F1). An edit must keep the bounded-probe sentence byte for byte.
Recommendation: add `AGENTS.md` and `z-nile/README.md` to Touched modules. State the new sentence: findings default to `one-off: <reason>`, and a lesson file is written only for a recurrence, a shipped defect or a second item. Add a `docs.spec` case that the old phrase is gone and the new one is present.
Erred: z-design
Upstream: none

Verdict: changes
