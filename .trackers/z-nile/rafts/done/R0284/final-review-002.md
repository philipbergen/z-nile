# Review 002: R0284 (final mode)
Inputs: 6dbf75066 (f0588's finished layer 8e10be580, base 889a5d758); final-review-001.md, final-refute-001.md, harvest.md, trace.md, f0588.md, mutants.md, guesses.md; `git diff 7bd7f0560 HEAD` (the code since round 1) and `git diff origin/main...HEAD`.

This is round 2: it checks the answers to round 1. An earlier try at this round stopped on the `REPOSITORY CHANGED` tripwire and gave no verdict. I read its notes and ran everything below again myself.

What I ran, in this worktree:
- `./zn check f0588`: 11/11 PASS, exit 0.
- `z-nile/check.sh --affected`: GATE PASSED (affected), exit 0; 74 passed, 0 failed in 9 spec files. The tripwire did not fire, and `core.hookspath` was unset before and after.
- `./zn trace R0284 --check`: `ok: R0284`, exit 0. The table was already filled and needed no change.
- `approval-project`, `approve-walk`, `theme-write`, `approval-facts`, `units-write` and `units-facts` specs with `ZN_LUAU_SPECS=run`: 87 passed, 0 failed. The gate skips these, because z-nile's Luau specs are suspended.
- Twelve mutants of the page's fixes on a copy of the app under `.cache/rev284b/`, and two of the engine's fix in a throwaway clone under `.cache/rev284/`.

## Round 1's findings
- F1: closed. Both places in `approvewalk.luau` write the registry name, and `samePairs` compares the project. `approval-project.spec.luau` fails when the ticket's project goes back to the tracker root, and when `samePairs` stops comparing the project. The page keeps the project in its section key and its filter; the mutant whose filter ignores the project is killed.
- F2: closed. Painting the list clears `AP.appliedHash`, so the next walk address applies its route; the mutant without that reset is killed. Removing `AP.note = null` there survives, but it changes nothing: every route that is applied sets the note again.
- F3: closed in the code. `paintHolders` compares what the list shows of the claims and workers, paints the list only when that changes, and leaves the walk alone. One field of the comparison has no test: F1 below.
- F4: closed. The cases and the mutant rows are there, and the two AC8 names are corrected.
- F5: closed. The four leftovers are gone.

No answer was a refutation.

### F1 [medium] No test sees a claim whose ticket alone changes
Where: z-nile/app/live.js:2118 (`holdersOf`); z-nile/tests/tooling/app-live.node.js:690 ("list holders: a claim on another unit is not the row's"); .trackers/z-nile/issues/active/f0588/mutants.md
Evidence: I replaced `[c.unit, c.raft, c.worker, c.activity]` with `[c.raft, c.worker, c.activity]`. `app-live.node.js`, `app-links.node.js` and `list.test.mjs` all exit 0. The case named above looks as if it covers this, but its step also moves the activity from `final-answer` back to `review`, so the list is painted for that reason. I then added a probe in which w2 holds c0002 with activity `design`, and the claim moves to c0001 with the same worker and activity. On the branch the c0002 row says "holder no worker". On the mutant it still says "claude w2 (design)". `mutants.md` has rows for the worker, the activity, the raft and the CLI, and none for the unit.
Critique: the code is right, so this is a missing test and not a wrong result. The change it misses is an ordinary one: a worker that finishes one ticket and claims the next for the same activity between two polls. Losing the field would bring back round 1's F3 for that case with every test green. The tempting fix is to add only the mutant row, citing the existing case, which does not fail on it.
Consequences: none. Only a tooling case and a row in `mutants.md` change. The step before the new one must show the holder on the row, or the case passes on the mutant too: my first probe did.
Recommendation: in that block of `app-live.node.js`, set the claim on c0002 and assert that the row names its holder, then change only `unit` to another ticket and assert "no worker". Add the mutant row that leaves out `c.unit`, applied and seen to fail.
Lesson: zz-test/no-vacuous-pass
Erred: zz-execute
Upstream: none

## Code checks
Round 1 recorded each check for the whole diff. These are for what changed since.
- Correctness: no finding. The rewrite of an old facts file happens once, because the next refresh compares the same names. No reader of `approvals.json` uses the project as a path: `approvalfacts.waiting` reads raft ids only.
- Sequestration: the diff lists one entry, `A acceptance/watch.txt`, which `./zn finish` writes.
- Weak tests: F1.
- Design adherence: R15 is now met. G19 records the producer's change, and `approvalfacts.luau` and `approvewalk.luau` are on the touched modules.
- Architecture rules: no finding. The registry is read through `projects.load`, its one reader.
- Performance: no finding. One short signature is built per state answer, and the list is painted only when it differs.
- Judged criteria: the ticket has none.
- Repository safety: no finding. The new spec works in a `trackerfix` fixture and names its own live folder.
- Everything in the first round: F1 is in lines added to answer round 1, so round 1 could not have seen it.
- Lessons: the harvest has five one-off entries, one per finding, and no new lesson file.
- Ruling line: the diff adds none.
- Bounded commands: no finding. Nothing new starts a process.
- Overrides: `none`, and no promoted spec changed.
- Mutants: F1.
- Comprehension goldfish: the fixes dropped or weakened none of R1 to R20.
- Evidence verification: the log's last two entries match my runs.
- Code simplification: no finding.

The design had no design review. Round 1 judged it and kept its level; nothing since changes that, so there is no Level line.

OC1 is still the owner's to observe. I did not open the page in a browser this round.

## Judged criteria (final mode)
None: the ticket's Judged section is `none`.

Verdict: changes
