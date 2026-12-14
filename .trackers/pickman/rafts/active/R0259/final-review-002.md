# Review 002: R0259 (final mode)
Inputs: branch head 83db64cff (layer commit ba0fbbe98, base 513a63859); final-review-001.md, final-refute-001.md; `git diff 193b55fde HEAD` (what changed since round 1) and `git diff origin/main...HEAD`; c0200.md, check.sh; origin/main at 03b6be6b3. Round 2 of 2: it checks the answers to round 1 only.

No findings.

## Answers to round 1
- F1 [high], answered fixed: accepted. The only change to `pickman/tests/acceptance/c0164/walls.spec.luau` is the `SHA` constant on line 17, now `1d86569120dd8c67e398c256736534ba9e87ef9ca8bbae81680ebdfaab094dcd`. The file's git blob is `dece50d9c3aa654edece2fa56f9211f53e82854c`, the one round 1 named, so `WALLS_SHA` and the three cases are untouched. walls.spec: 3 passed, 0 failed, executed with the spec cache off. It is the 16th entry under `Overrides:` (c0200.md:185), and the Verification log records the deviation from the Design's 15. I repeated the path search for every existing spec the diff edits, over the tests of pickman, arcade, portal, snake, invaders and asteroids. The only specs that pin an edited spec are c0380's narrowed.spec (named, updated), c0164's walls.spec (this fix) and c0200's own. arcade's f0199 travel.spec also names one, and the refutation accounts for it as a comment. No other promoted spec is left unnamed.
- F2 [low], answered fixed: accepted. `requirer` in `pickman/tests/lib/fakeengine.luau` now asks whether the path's own table holds the name before it looks at an override, so `{ Travel = spy }` cannot serve `Shared/Logic/Travel` and `{ Session = spy }` cannot serve `Arcade/Logic/Session`. With no override the served paths are the same as before. The one existing caller that passes an override, f0065's sessions.spec, passes 3 of 3. The new `tests/place/fakeengine-paths.spec.luau` has both refusals, each matching the "no module for require" text for its exact path, and both positive cases; 2 passed, executed with the cache off. By reading, its refusal case fails on round 1's code, which returned the spy for both paths. I did not run that mutant myself.
- The refutation says 6c49274f0 reverted the F2 fix by accident and 7ff76e81c restored it. The finished stack holds the restored text: `pickman/` at HEAD differs from 7ff76e81c only by the generated `fakeengine-paths.watch.txt`.

## What I ran
- `./zn check c0200`: 5/5.
- All of pickman's specs through the spec cache: 2157 passed, 0 failed, 317 spec files, all cached.
- The same with `ZN_SPEC_CACHE=off`: **2156 passed, 1 failed, and the repository tripwire fired.** See the next section.
- `./zn trace R0259 --check`: `ok: R0259`. `./zn lessons --check`: ok.
- Not run: `z-nile/check.sh --affected`, and the mutant of F2. I stopped running specs when the tripwire fired.

## Repository tripwire: reported, not repaired
The uncached run ended with `REPOSITORY CHANGED during the test run`. The one difference it printed is that the shared git config had `core.hookspath /Users/philipbergen/.cursor/agent-hooks/…` before the run and did not have it after. The one failed case is the same thing seen from inside: `tests/meta/fence.spec.luau :: every git this run starts refuses ref updates in this repository` expected no hooks path and got Cursor's. I did not change the config, and I do not know which process removed the key.

This is the cause already described in Q1 of this raft's dispatch, a Cursor agent setting `core.hookspath` in the shared repository. Nothing in this diff writes git configuration, so it is not a finding against the raft. It can still stop `./zn done`: if the key is back when that step starts, fence.spec fails there too. The answer to Q1 covers that case.

## Code checks
Round 1 recorded every check on the whole diff. These are the ones the answers could have changed.
- Correctness: sound; see the two answers above.
- Sequestration: the only entry is the added `acceptance/watch.txt`, which `./zn finish` generates. No sequestered spec or `check.sh` changed.
- Weak tests: the new spec asserts through the fake's public `server` and `boot`, and has negative cases.
- Design adherence: the two deviations (the 16th spec, the override rule) are in the Verification log with their reasons. No outcome is dropped.
- Architecture rules: no file under `pickman/src` changed since round 1.
- Performance: no runtime change since round 1.
- Repository safety: no guard, hook, fence or script is touched, and the new spec runs no command and writes no file.
- Everything in the first round: not reopened; nothing in the changes gives a reason to.
- Lessons: F1's harvest line extends `z-design/override-search-every-require-spelling` with the search by path. F2 is recorded as a one-off. Both copy round 1's `Erred:` and `Upstream:`.
- ruling line: none added.
- Bounded commands: the changes start no process.
- Overrides: 16 named; the diff edits those 16 promoted specs and no other.
- Mutants: the table's rules are unchanged since round 1 killed all eight.

## Design
c0200 has a passing design review (002). No level is raised.

## Trace
`trace.md` names the layer commit ba0fbbe98, and AC4's cell now cites the 16 overrides. No line is stale.

## Judged criteria (final mode)
None: c0200 has no Judged criterion.

Verdict: approve
