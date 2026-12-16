# Review 001: R0314 (final mode)
Inputs: HEAD 4888baf8a (layer c0636 at 4547c0817, trace skeleton on top), origin/main 2a1890839 after `./zn sync --fetch`, merge base 9104ef6bf; `git diff origin/main...HEAD` (nine promoted specs under `z-nile/tests/acceptance/`, c0636's tracker files); `.trackers/z-nile/issues/active/c0636/{c0636.md,check.sh,guesses.md,acceptance/narrowed.spec.luau,acceptance/watch.txt,results.txt}`; `./zn capture c0636`; f0617.md (the consumer of this narrowing); c0524.md Overrides line.

Commands this review ran, with what they printed:
- `./zn check c0636`: `PASS AC1`, `PASS AC2`, `2/2 criteria passed`.
- `z-nile/check.sh --affected`: selected the nine narrowed specs plus `c0049/spec-isolation`, but ran 4 files: `c0116/docs` 4/0, `c0049/spec-isolation` 5/0, `c0552/record-spend` 1/0, `c0522/new-status-close` 1/0, `11 passed, 0 failed, 4 spec files`, `GATE PASSED (affected)`.
- `lune run tests/run --` on the six slow-tier specs, from `z-nile/`: commands-claim 6/0, commands-prep 5/0, claims 21/0, issue-design 2/0, plan-cli 6/0, recombine 9/0 (`49 passed, 0 failed, 6 spec files`). With the gate's 6 cases, all 55 cases of the nine specs are green on today's tooling.
- `./zn trace R0314 --check` on the filled table: `ok: R0314`.

### F1 [medium] c0522's f0617 branch requires the legacy Luau leg to write `refs/zn/state/status`, which that leg never does, so the narrowing cannot keep `new-status-close` green once f0617 lands
Where: z-nile/tests/acceptance/c0522/new-status-close.spec.luau:313-323 (pinned as Exact edits item 8, c0636.md:61, and Rule 3, c0636.md:47)
Evidence: this spec checks parity between two legs. `wtL`/`bareL` runs `./zn` copied into a fixture with `z-nile/engine` and without `z-nile/go` (copyTooling, lines 65-80), so it runs the legacy Luau engine ("match legacy Luau byte-for-byte", the case name). `wtG`/`bareG` runs the Go binary. f0617 changes only Go (f0617.md:32, :276): its `status c0010 new` writes the `unblocked` event to `refs/zn/state/status` and no `provenance.md` commit to main. The Luau leg still commits `provenance.md` on main. So `provResG.ok` is false and the spec takes the else branch, where `t.expect(busL.ok).toBe(true)` (line 316) fails, because the Luau engine never creates `refs/zn/state/status` in `bareL`. The else branch passes only when both legs write the bus, and while the reference leg is Luau that never happens. No test runs this branch today: AC2 covers only the legacy branch, and E2 tested the helper logic in a throwaway repo, not this two-leg spec.
Critique: Rule 3 assumes the two legs change storage together. The Problem says the nine specs "block f0617", and the Solution is that they pass under f0617's layout. For this spec, the chore does not deliver that. f0617.md:432 depends on c0636 having narrowed it and does not name it on its own Overrides. The fix the author will want is to edit the c0522 hunk in place. But AC1 pins that file's whole text against the hunks in the sequestered `acceptance/narrowed.spec.luau`, so any edit turns AC1 red, and the author must not edit a sequestered spec.
Consequences: whoever fixes this must also decide what the Luau leg means once f0617 lands. That leg cannot survive anyway: c0524 (in f0617's chain through c0611) deletes `z-nile/engine/*.luau`, which this spec copies, and c0524's Overrides line does not name `c0522/new-status-close` (its Q3C retirement covers only static `@znile/engine` requires, and this spec has none). So the spec's reference leg has to be rewritten or retired before f0617 either way. Whatever c0636 pins now must agree with that rewrite, or it gets overridden a second time.
Recommendation: escalate to the user (it changes a sequestered pin or another ticket's design). Options: (a) rework c0636's design so each leg is checked on its own: G must have the bus record with `"unblocked"` and `who c0010` showing it; L must have either `| unblocked |` in `main:provenance.md` or a bus record. Compare normalized text only when both legs hold `provenance.md`. Add a two-leg E2 case (L legacy, G bus) that runs the else branch. Cost: back to design, re-pin item 8, one more round. (b) Land c0636 as it is and record in f0617 (or c0524, which must rewrite the Luau leg anyway) that `c0522/new-status-close` is overridden again there, with that ticket's Overrides naming it. Cost: a design edit on that ticket and a second override of the same file. (c) Leave it. Then f0617 goes red on this spec, which is the outcome c0636 exists to prevent. I recommend (b) placed on c0524: that ticket already has to replace this spec's Luau leg, and a per-leg check written now would be rewritten there.
Lesson: z-design/run-the-other-rafts-specs
Erred: z-design
Upstream: none

### F2 [low] The design's "Skipped checks" says all nine narrowed specs run in `--affected`; the gate runs three of them, and the Verification log's "GATE PASSED" covers only those
Where: .trackers/z-nile/issues/active/c0636/c0636.md:42 ("all nine modified specs DO run in `--affected`"), c0636.md:147 (Verification log), results.txt
Evidence: `z-nile/check.sh --affected` in this review listed all nine as selected but ran only `c0116/docs`, `c0522/new-status-close`, `c0552/record-spend` (plus spec-isolation). The six slow-tier specs (`z-nile/tests/slow.tsv` lines 4, 10, 27, 30, 35, 72) were dropped without a SKIP line, and the gate reported `4 spec files`. Finish's `results.txt` holds the same four, with no case from `acceptance/narrowed.spec.luau`. So `./zn trace --check` refuses a `narrowed.spec.luau` citation ("did not run green for ticket c0636"), and the trace cites check.sh:12 and :14 instead. The six specs ran only through AC2's check.sh line (and in this review, 49/49).
Critique: nothing is red. But the same sentence also says the slow tier skips these six unless they are changed or named, which contradicts "all nine run". A reader of the log would think the merge gate re-proves them. The merge's `--full` gate skips the slow tier, so after landing only watch-net's `--slow` run covers them.
Consequences: none beyond the record. The check.sh line already names every slow spec, as zz-test requires.
Recommendation: add a line to the Verification log (not sequestered) saying which run covered which specs: AC2 ran the nine (55 cases), and `--affected` ran three of them. Leave the check as it is.
Lesson: z-design/guards-name-slow-tier-specs
Erred: z-design
Upstream: none

### F3 [low] After promotion, `narrowed.spec.luau`'s whole-file pin checks only the pin library itself
Where: .trackers/z-nile/issues/active/c0636/acceptance/narrowed.spec.luau:939-943 (the non-sequestered branch of `verifyWholeFilePin`) and :1145-1151 (Case 10 after promotion)
Evidence: once promoted, the spec asserts `pin.digest(pin.joined(text, m.comment)) ~= pin.digest(text)` and the same for `pin.without`. Both hold for any text. So after `./zn done`, each per-spec case reduces to its four or so `has()` substring pins, and Case 10 to nine `fs.isFile` checks. The design calls these "permanent structural + mutant-kill assertions" (c0636.md:69), but they catch no mutant of the nine specs.
Critique: dropping the whole-file pin after promotion is right, since later tickets must be able to edit these specs. But checks that cannot fail cost run time and make the spec look stronger than it is. c0635's promoted `narrowed.spec.luau` uses the same pattern.
Consequences: none for this raft. The substring pins are what the promoted spec really protects.
Recommendation: no change here (the file is sequestered). The author harvests it so that a later narrowing spec's promoted branch drops the self-check, or says in a comment that it keeps only substring pins.
Lesson: zz-test/no-vacuous-pass
Erred: zz-test
Upstream: z-design

## Code checks
- **Correctness**: every added helper (`stateRefTip`, `stateStatusRecord`, `stateChanged`, `stateCommitCount`, `originStamp`/`originStatus`, `readItemSpend`, `readSpendFiles`) is read-only against the fixture origin or worktree. On today's tooling each dual-mode check takes the legacy branch, and that branch keeps every original assertion. If a command stops publishing, the else branch runs and fails: `stateChanged` returns `{}`, or `busL`/`busG` is not ok. `string.sub(stamp, 1, 9) == "preparing"` rejects `prepared`. `has(record, '"preparing"')` and `'"unblocked"'` match f0617's `state` and `unblocked` JSON keys (f0617.md:58-69). The one wrong branch is F1. `./zn check c0636` 2/2 and all 55 cases green, as listed above.
- **Sequestration**: the diff over `.trackers/**/check.sh` and `.trackers/**/acceptance/**` lists only `A .trackers/z-nile/issues/active/c0636/acceptance/watch.txt`, which `./zn finish` generates (zz-review/finish-watch-is-generated). It names `z-nile/tests/lib/{pin,renamed,t}.luau`, the libraries the ticket's spec requires. No spec or check.sh changed. No `Prep reference:` line is needed: the check does not judge sequestered files against a prep commit.
- **Weak tests**: F3. No narrowed case depends on the wall clock or on randomness. Each widened assertion still catches the mutant it caught before, through the legacy branch (zz-test/narrowing-keeps-each-members-check): no publish, two commits, the wrong file set, refusal wording that names the local status, and a missing spend row (`#files == 1` replaces `fs.isDir(spendDir)`).
- **Design adherence**: AC1's whole-file pin passes, so the nine files are exactly the merge base plus the 30 designed hunks. The Verification log records no deviations. The design's "all nine run in --affected" claim is F2.
- **Architecture rules**: the specs require only `@lune/*` and `@tests/lib/*`. Every added git call goes through `fixture.exec`/`fixture.git` against fixture repositories. No source or engine file changed (Case 10's runtime diff is empty).
- **Performance**: at most two `git rev-parse`/`show` calls per dual-mode check, in a tiny fixture repo. Run times match prep's E1 (claims 97.6s, recombine 53.5s).
- **Judged criteria**: none (Judged and Observed are both `none`).
- **Repository safety**: the fixture git calls are reads (`rev-parse`, `show`, `ls-tree`, `diff --name-only`, `rev-list --count`) on fixture repositories. `narrowed.spec.luau` runs `git merge-base`, `show`, `diff --name-only` and `ls-files --others` in the real checkout. These are reads, the same pattern as the promoted c0572 and c0635 pin specs. No `check.sh` runs a command outside `tests/run`. No guard file (`fence.luau`, `fence.sh`, `git-hooks/`, `ac.sh`, `repo-fence.spec.luau`, `sigguard`, `proc`) is touched. No signal or kill call, model CLI, `open`, `osascript` or daemon. I checked the "Caught only by review" list item by item; none applies.
- **Everything in the first round**: the whole diff was read. F1-F3 are everything found.
- **Lessons**: searched `override`, `narrowed`, `pin`, `vacuous`, `parity`. They apply as cited in F1-F3. There is no `harvest.md` yet, so no author lesson to judge.
- **Ruling line**: the diff adds no `shipped:` or `Ruled (user, …)` line.
- **Bounded commands**: no `nohup`, `setsid`, `alarm` or bare `lune run` in check.sh. E1-E3 ran under `./zn run --time` (c0636.md:101-103). The Verification log's runner call is the spec runner.
- **Regressions and the Overrides check**: the diff changes exactly the nine promoted specs on the `Overrides:` line (c0636.md:110). `done/{c0053,c0116,c0522,c0552}/check.sh` are unchanged and still name them (AC1's `checkRuns`). Everything green, as listed above.
- **Mutants**: exempt. The layer changed only `*.spec.luau` files and tracker bookkeeping, and `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`. The Verification log says so.
- **Comprehension goldfish**: Rule 6's untouched race blocks in `c0116/claims.spec.luau` and every other original assertion survive in the legacy branches. The hunks drop no requirement.
- **Evidence verification**: the log's `./zn check c0636` 2/2 and 55-case counts were reproduced here. Its "GATE PASSED" is true but narrower than it reads (F2).
- **Code simplification**: the helpers are copied into each of five specs, a choice the design records (Maintainability: no shared test-lib coupling). F3's self-checks are the only dead weight.

## The design nobody reviewed (c0636, risk normal, no design-review file)
- Rules and mutants: `Mutants: mutants.md` is present, and the Design names Rules 1-6 as sentences.
- Unknowns: E1-E3 ran, bounded, and their results are recorded. One unknown was missed: what the reference leg of a two-leg parity spec writes under f0617 (F1).
- Acceptance: AC1's exact whole-file pin plus AC2's live run means a wrong or hard-coded implementation cannot pass check.sh.
- Completeness and regressions: covered above. Overrides are complete and Affected specs match `z-nile/affected`.
- Architecture: no source change.
- Scope fidelity: the capture's one Problem sentence gains detail only (the nine paths and the reason). The Solution restates it. The Non-goal (f0617's own work) drops no captured outcome. The captured outcome has AC1 and AC2. Within this raft it is met on today's tooling; for f0617's layout it falls short only for c0522 (F1).
- Guesses G1 and G2 both carry evidence (f0617 Rule 1.2, the disjoint hunk lines). G2's disjointness from c0524 and c0638 checks out against c0524's Overrides line (only line 215 of `c0116/docs.spec.luau`).
- Level: normal fits. This is a narrowing of specs with no guard, gate or data move, and F1 is a hole a design review might have caught but does not make the ticket risky.

## Judged criteria (final mode)
none

Verdict: changes
