# Review 003: R0159 (final mode)
Inputs: top layer `R0159/1/c0458` at its finish commit 507887ab620d83727665e56264a49eb975ab30b5 ("c0458: Collapse reviews and tighten caps") and 8716f3ab8 above it ("trace repointed at the re-finished layer (round 2)"), on `origin/main` 4c32695e5 at the start and at the end of the review; `final-review-002.md`, `final-refute-002.md`, `harvest.md`; the round's fix commit b18ebd3da (`git show b18ebd3da`: 9 files, +69 and -9); `c0458.md`, `R0159.md`, `trace.md`. This is round 3, the last of the 3 a risky raft has: it checks the answers to review 002 and the lines those answers changed.

## What I ran
- The re-finished layer is the fix chain and nothing else. `git diff --stat 84b99e0ea HEAD` (the rebased chain against the squashed layer) lists 4 files, all written by `./zn finish` or the trace commit: `results.txt`, the spend rows, `spend.md` and `trace.md`.
- `z-nile/check.sh --affected`: GATE PASSED, 1694 passed, 0 failed, 232 spec files, lint 0 errors and 0 warnings, 199.9 s wall. Round 2 had 1693: the difference is the one new case.
- `./zn check c0458`: 4/4 PASS.
- The sequestration diff: one line, `A z-nile/.tracker/issues/active/c0458/acceptance/watch.txt`, as in rounds 1 and 2.
- The four mutants review 002 named, on a copy of the layer under `.cache` with its own repository (committed as `@example.invalid`), one engine line changed per mutant, `light-path.spec` run there through `./zn run`. The copy is removed. All four die, each where the Verification log says:
  - M1 (`workread.luau:480` as `lightWhy = lightWhy`): red at `light-path.spec:1469`, 26 passed and 1 failed.
  - M2 (the same line as `lightWhy = nil`) and M3 (`dispatcher.luau:344` without `verdict.claimed and`), in one run because they die in different cases: M2 red at `:1590` (the new case), M3 red at `:1475`; 25 passed and 2 failed.
  - M4 (no builder guess for a raft that is not marked light): red at `:1480`. My mutant searched the raft document's path instead of its text, so it guessed for no raft at all and is also red at `:883`; for a raft never marked light it is the same change as the author's M4, whose own log shows the one failure in that case.
- `c0117/dispatch-cli.spec` (slow tier), on the same copy with one probe line added after the seven new assertions: 23 cases passed, and in the 24th every assertion of the spec's own passed (`:391` to `:398` included). The only red was my probe, which expected the attempt history to grow by one entry across the `--mode final` run and found two: the CLI's attempt (123 tokens, `dispatcher.luau:1459`) and the "the reviewer wrote no review" entry (0 tokens, `dispatcher.luau:1552`). So the state the new assertions read is the final-mode run's own, not what the design-mode half of the case left behind. I did not run the spec a second time without the probe.
- `./zn trace R0159 --check`: `ok: R0159` at the start and at the end, with `origin/main` still at 4c32695e5, the layer's base. I read every cell again: the 42 engine lines, the 15 lines of `c0458.md`, `check.sh` 12 to 15, the six spec lines, `.models.toml:176` and `z-nile/README.html:322`. Each holds what its cell says. The round moved none of them: `light.luau` and `modelcmd.luau` changed line for line, the new line of `c0458.md` is 223 (no cited line comes after 215), and the table cites no line of `light-path.spec` or `dispatch-cli.spec`. I changed nothing in `trace.md`.
- `./zn lessons --check`: ok. `./zn rounds R0159`: "round 2 answered; run final review round 3 of at most 3". `./zn model final-review --for R0159`: exit 0, `ultra`, and the builder-guess note on stderr.

## The answers to review 002
All four are answered `fixed`, so there is no refutation to accept or re-raise.
- F1 (the trace check failed because main moved): accepted. The layer is restacked on 4c32695e5, `Commit:` names 507887ab6, and the check passed at the start and the end of this review. The cells are right (above).
- F2 (the walk's half of F8 pinned only by a pure case): accepted. The three additions are in `light-path.spec`: the new case asks `work next` for a grown light raft at its final review (`:1577` to `:1593`), and the three-ticket case asserts that a raft never marked light is told nothing by `work next` (`:1469`) and by the dispatcher's dry run (`:1475`). M1, M2 and M3 each die on its own assertion. `light.luau`'s `BOUND` comment now says the reason reaches the final review, which is what `work.lapsedNote` does (`work.luau:518`, `:539`, `:550` and `dispatch.luau:259`). The case costs gate time that an existing case could have saved: F1 below.
- F3 (nothing pinned the answer to F10): accepted. The three-ticket case asks `./zn model final-review --for <R>` for a raft never marked light with no build row and expects no `same-model` and the guess note (`:1477` to `:1480`); M4 dies there. The light raft's N4 case expects no "took the light path" (`:884`). The comment above `modelcmd`'s authors is reworded for every raft.
- F4 (the removed stream case's other pins): accepted. The seven assertions are in the final-mode half of the case (`dispatch-cli.spec:391` to `:398`), they pass, and my probe shows they read the final-mode run's own state. The candidate lesson is written as `zz-review/a-removed-case-hands-on-its-other-pins`.
- The Verification log's slow-tier total now says 4 failed cases in 3 files.

## Findings

### F1 [low] The answer to F2 gave the gate's slowest spec a 27th case with its own fixture, for three assertions the existing grown-raft case can hold
Where: `z-nile/tests/tooling/light-path.spec.luau:1577` to `:1593` (the new case, fixture `c0458-lapsed-github.com`); `:823` to `:854` (the existing case "c0458: a raft that took the light path and is not light needs no code review: done does not ask for one", fixture `f0420-light-grow-github.com`, with the comment at `:849` and `:850`); `z-nile/skills/zz-test/SKILL.md:107` (Monitor continuously).
Evidence: the `slowest:` lines of this raft's gate runs name `light-path.spec` first every time: 151.2 s with 25 cases (the run before review 001), 159.1 s with 26 (after round 1's answers), 166.7 s with 27 (after round 2's, the author's finish) and 169.5 s in my gate, whose wall was 199.9 s and whose next spec took 108.8 s. Each answer round added one case that builds its own fixture, and about 8 s. The new case builds the raft the existing case already builds (c0010 at `risk: easy`, readied as light, `light.BOUND + 20` lines), commits a trace skeleton and asks the walk. On my copy I put the trace commit and the three assertions into the existing case, after its dry-run assertions (`:851` to `:853`) and before `docPath` (`:854`), and deleted the new case: 26 passed, 0 failed, with no other line of that case changed.
Critique: zz-test says a spec that dominates the gate, or whose time creeps up between runs, is optimised now when it is in the touched modules; this spec is both, and this raft touches it. The refute names the cost ("one more light fixture (about 20 s)") and keeps it. Review 002 led there: its Recommendation allowed "its case or one beside it", and its Consequences called a case beside it simpler without saying what a fixture costs in the gate's slowest spec. The tempting answer is to leave it because the gate is green.
Consequences: with the assertions moved, M2 dies in the existing case and no longer in a case of its own; the sentence has one source in the walk (`work.luau:373`), so `lightWhy = nil` still removes it, but the kill must be run again and recorded. The comment at `:849` and `:850` says "here the walk is at trace", which stops being true at the moved lines. The Verification log names the case `light-path.spec :: R0159 final-review-002 F2` and "M2 (the F2 case)". The layer changes, so it is finished and restacked again and `Commit:` set; `trace.md` cites no line of this spec. No review reads this fix, because round 3 is the last: it should be this move and nothing else.
Recommendation: move the trace commit and the three assertions (`:1584` to `:1591`) into the existing case between `:853` and `:854`, delete the case at `:1577` to `:1593`, and reword the comment at `:849`. Run M2 on `light-path.spec`, record it red at the moved line, and reword the Verification log's two mentions of the case. Then finish, restack, set `Commit:` and run `./zn trace R0159 --check`.
Erred: zz-test
Upstream: zz-review

## Candidate lessons
The lead writes each one if it agrees.
- For zz-review, from F1: a Recommendation that asks for a new case says which existing case's fixture can take the assertions, and what a case of its own costs when the spec is among the gate's `slowest:`. Why: rounds 1 and 2 of R0159 each asked for a case in `light-path.spec`, each case got its own fixture, and the gate's slowest spec went from 151 s to 170 s. Check: is the spec this Recommendation adds a case to on the gate's `slowest:` line, and which existing case already builds what the new assertions need?
- For zz-execute, from how this round's mutants were run (no finding: the fix commit holds no mutant line; `workread.luau` and `dispatcher.luau` are not in b18ebd3da, and `light.luau` and `modelcmd.luau` only in comments): a mutant is run on a copy under `.cache` with its own repository, never by editing the layer's own worktree. Why: `.cache/c0458/mutate.sh` changed the engine file in the raft's worktree and copied a backup over it after the spec run, with no trap; a stop at the `./zn run` limit would leave the mutant in the tree for the next `git add -A`. Check: if this mutant run is stopped halfway, what does the next commit of this worktree add?

## Code checks
Each check was applied to the lines the round changed (`git show b18ebd3da`); rounds 1 and 2 judged the rest.
- Correctness: the affected gate and `./zn check c0458` are green. The two engine edits are comments (`light.luau:25` and `:26`, `modelcmd.luau:267` to `:269`), and each says what the code does.
- Sequestration: passes; the one line is the generated `acceptance/watch.txt`.
- Weak tests: the new assertions are not weak: each of M1 to M4 dies on its own line, and the `dispatch-cli` pins read the final-mode run's own state. F1 is about what one case costs, not what it proves.
- Design adherence: the round adds no behaviour. The Verification log records the answers and the mutants. No outcome is dropped.
- Architecture rules: no module, require or signature changed.
- Performance: no engine code changed. The gate's own time is F1.
- Judged criteria: none.
- Repository safety: the new case builds its repository with the spec's `build` and `start` helpers under `.cache` and pushes only to that fixture's origin; the `dispatch-cli` additions are assertions. No fence, hook, jail or `check.sh` command changed.
- Everything in the first round: round 1 did; this round found F1 in the round's own changes.
- Lessons: the one lesson the author added (`zz-review/a-removed-case-hands-on-its-other-pins`) is one a different raft could fail, and `when: both` fits a lesson for a reviewer's Recommendation. The four harvest lines carry review 002's step lines. No existing lesson covers F1 (searched "slowest", "slow gate", "fixture build", "gate time").
- ruling line: the fix adds no `shipped:` key and no `Ruled (user, …), shipped: no` line.
- Bounded commands: the fix starts no process. The author's mutant runs went through `./zn run --time 900`, and mine through `./zn run`. How the author's were run is the second candidate lesson above.
- Overrides: the round changed one promoted spec, `tests/acceptance/c0117/dispatch-cli.spec.luau`, which c0458's `Overrides:` line names with the cases moved to `--mode final`; the pins added are the removed case's, moved there. All ten promoted specs the stack changes are still named.

## Designs nobody reviewed
None: c0458 is the raft's one ticket and has a passing design review at risky (`design-review-008.md`, approve). No ticket is raised.

## Judged criteria (final mode)
None: c0458 lists no Judged criterion.

Verdict: approve
