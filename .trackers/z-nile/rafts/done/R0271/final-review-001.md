# Review 001: R0271 (final mode)
Inputs: 4309fed84 (`git diff origin/main...HEAD`; layer commit 94fc4fad8), c0571.md, R0271.md, both check.sh files, `.cache/dispatch/R0271/answered-1.md`

The path rewrite is correct. None of the rewritten specs I ran still fails on a missing file. What fails now is content that the tickets have not built yet. `./zn check c0571` passed 1/1, `z-nile/check.sh --affected` passed, and `./zn trace R0271 --check` is ok. The findings are about what the rewrite leaves behind and what is not written down.

### F1 [medium] The exception that lets this diff edit other tickets' sequestered specs and change their assertions is recorded only in an untracked cache file, and c0571.md still says the opposite
Where: .trackers/z-nile/issues/active/c0571/c0571.md:35 (Short note, Change), :90 (Verification log), :93-94 (`## Open to the human` / `none`), and the capture's Non-goals
Evidence: The Non-goal and the Short note say an assertion that would change under the rewrite "is left as it is and listed under Open to the human". The diff rewrites such assertions: `portal/issues/c0210/acceptance/override-12.txt:149-150`, `override-13.txt:153,156`, `portal/issues/f0209/acceptance/docs.spec.luau:63-64` and `portal/issues/active/f0396/acceptance/place.spec.luau:171`. The list under Open to the human is `none`. No `Decided with the user` or `Scope decision` line covers either answer. The only record is `.cache/dispatch/R0271/answered-1.md` (Q1: A, Q2: B), which is not in the repository and which the pull request cannot show. It also says the assertions were "listed in the finish commit", but commit 94fc4fad8's message is only `c0571: Waiting specs read moved docs`.
Critique: A reader of the merged tree sees 15 modified sequestered files, a document that forbids part of that, and a log line pointing at a file that will not exist. The tempting fix is one more sentence in the Verification log, which leaves the Short note and Non-goals contradicting the diff.
Consequences: The record must quote the answers as they are and must not paraphrase them into something wider. The exception is for this chore only. The capture's existing text stays, and only `Scope decision` lines are added. Editing the document changes its design hash, and c0571 already awaits `./zn approve c0571`.
Recommendation: Add to c0571.md two `Scope decision (user, 2026-12-13): ...` lines that quote the Q1 and Q2 answers from answered-1.md. Under them, list the rewritten assertion lines named above, and drop the "listed in the finish commit" claim by not repeating it. Name the pull request or session where the answers were given, so the owner can confirm them. I could not tell from the file who wrote it.
Erred: zz-execute
Upstream: none

### F2 [medium] f0209's design still tells its executor to write the old sentence, which its rewritten spec now rejects
Where: .trackers/portal/issues/f0209/f0209.md:79 against .trackers/portal/issues/f0209/acceptance/docs.spec.luau:63-64
Evidence: f0209.md:79 says to add to `pickman/.tracker/game-design.md` the sentence "Since f0209 the experience's start place is the portal (`portal/.tracker/game-design.md`), ...". The spec this diff rewrote now requires "... is the portal (`portal/game-design.md`), ...". An executor who follows the design word for word gets a red sequestered spec that they may not edit.
Critique: Before this change that spec failed on a missing file. Now it fails, or passes, on the sentence's exact text, and the two documents disagree on it. The tempting fix is to leave it for f0209's executor to discover.
Consequences: Editing f0209.md changes its approval hash. That costs nothing extra, because this diff already makes f0209's approval stale (F4). `experiments/prototype.patch` holds the old sentence too. It is an experiment record and does not need to change. It is not a sequestered file, so the answer "no further sequestered edits" does not cover it.
Recommendation: In this branch, change the quoted sentence at f0209.md:79, and the path naming the file it goes into, to the home paths (`portal/game-design.md`, `pickman/game-design.md`). Note that edit in c0571's Verification log so the owner sees it when re-approving f0209. No new spec case is needed, because f0209's docs.spec already pins the sentence.
Erred: z-design
Upstream: none

### F3 [low] The new guard spec is never selected when the files it reads change, and it duplicates its own walk
Where: z-nile/tests/tooling/waiting-doc-paths.spec.luau:38-64, z-nile/tests/tooling/waiting-doc-paths.watch.txt
Evidence: `lune run z-nile/affected -- .trackers/snake/issues/f0211/acceptance/moves.spec.luau` prints nothing, and so does the same command on d0149's docs.spec. The watch file lists only `.luaurc` files and three test libraries, while the spec reads every not-done ticket's acceptance files and check.sh. So a change that brings a stale path back passes `--affected` and is caught only by `--full`. The `active` and non-`active` branches also repeat the same walk-and-filter block.
Critique: The guard does work in a full gate, and no stale path slips through today. The tempting fix is to hand-edit the watch file, which `./zn finish` rewrites.
Consequences: A row in `z-nile/tests/inputs.tsv` for the six trackers' `issues/` folders would make every change to them run this spec. It is cheap, but it can turn a capture's gate red for a path string. That is the guard doing its job.
Recommendation: Add `z-nile/tests/inputs.tsv` rows for this spec naming `.trackers/<project>/issues/` for the six projects, and confirm the `affected` command above then lists it. Collapse the two branches into one local function that walks a ticket folder and filters it.
Lesson: zz-test/specs-read-sources-through-the-selector
Erred: zz-test
Upstream: z-design

### F4 [low] The record names tickets that were not changed and leaves out what the owner has to do next
Where: .trackers/z-nile/issues/active/c0571/c0571.md:34, :36 and Verification log
Evidence: The Short note lists 10 tickets and names c0182 and c0392 in Files. The diff changes 8 tickets. `git grep -E '\.tracker/(architecture|game-design)\.md' 6e456301d` finds no acceptance file or check.sh in c0182 or c0392. Both still read other moved paths: `c0182/acceptance/narrowed.spec.luau:113` reads `.tracker/issues/done/<id>/check.sh` and `c0392/acceptance/narrow.py:20` reads `.tracker/issues/done/c0210`. These are outside this chore's Solution. Separately, `./zn approve f0396 --check` and `./zn approve f0209 --check` now report a changed contract. On origin/main both specs matched the hashes in approval.md, so this diff is what makes the two approvals stale. The record names neither.
Critique: The owner accepted that "affected tickets" need re-approval, but is not told which ones. Someone reading the Short note would also believe c0182 and c0392 are now fixed.
Consequences: none. f0396 is being built on `origin/R0203/1/f0396`, which already carries the same two-line rewrite, so the hunks are identical and do not conflict.
Recommendation: In the Verification log, state that 15 files in 8 tickets were changed, that c0182 and c0392 name no moved doc (and still read moved `.tracker/issues/` paths, outside this chore), and that f0209 and f0396 need `./zn approve` again.
Erred: z-design
Upstream: z-idea

## Code checks
- Correctness: `./zn check c0571` passed 1/1 and `z-nile/check.sh --affected` passed. I ran the rewritten specs of d0149, f0234, f0235, f0209 and f0396. Their remaining failures are unbuilt content, not missing files. The snake edits are header comments only.
- Sequestration: the diff lists 15 `M` files under `.trackers/**/acceptance/**`, no check.sh, and no promoted spec. This would be high without a ruling. answered-1.md Q1 gives one (option A). F1 is about recording it. The edits were committed at 23:04 on 2026-12-13, before the answer file's time of 23:39.
- Weak tests: the spec has a non-empty-walk guard and reports each offending `file:line`. It matches only the two literal strings on one line, so a path built from parts would escape it. I found no such form in the current tree.
- Design adherence: the rewritten assertions deviate from the Short note and the Non-goals (F1).
- Architecture rules: no game source changed.
- Performance: nothing runs in a game. The spec is a short file walk.
- Judged criteria: the ticket has none.
- Repository safety: the spec only reads. No check.sh, script or guard changed.
- Everything in the first round: this is the whole diff.
- Lessons: the diff adds no lesson. F3 repeats one.
- Ruling line: the diff adds no `shipped:` line.
- Bounded commands: nothing in the diff starts a process.
- Overrides: `Overrides: none` holds. No promoted spec changed.
- Mutants: not required, since c0571 is `risk: easy`.
- Comprehension goldfish and evidence: the check, the affected gate and the count of 15 files match what I saw. I did not rerun `promote-check`. The "listed in the finish commit" claim in answered-1.md is false (F1).
- Code simplification: the duplicated walk (F3).

## The design nobody reviewed
c0571's short note is about as small as the change itself, and the easy level holds. Its ticket list is wrong (F4). It did not ask whether the other tickets' design text quotes the same paths (F2).

## Judged criteria (final mode)
None on this ticket.

Verdict: changes
