# Review 002: R0278 (final mode)
Inputs: HEAD acd96cbcc2a28fc1d97aac8d4a68e33ede5a228f (refinished layer 5be0f32a1, trace acd96cbcc), origin/main fde088e94; round 1's head 9fceabeac; `git diff 9fceabeac HEAD` over z-nile/, c0585's folder and R0278's folder (the answers), and `git diff origin/main...HEAD` for the whole stack; final-review-001.md, final-refute-001.md, harvest.md, c0585.md, mutants.md, results.txt, trace.md. The fix commits b0a2d4b58 and 1823776b7 named in the refute are folded into 5be0f32a1. Reviewer: claude-opus-5-5 (`./zn model final-review --for R0278`: level normal; the builder's model is a guess, so same-model is not reported). Round 2 of 2 (normal): the settling round.

Commands run by this review:
- `./zn trace R0278 --check`: `ok: R0278` (no stale line). Spot-checked its cites: boundcmd.luau:24 is `RUN_MAX_TIME`, c0585.md:134 is `## Regression guard`, c0585.md:145 is the `Overrides:` line.
- `lune run tests/run -- tests/tooling/boundcmd-cap.spec.luau tests/acceptance/f0480/payload-cmds.spec.luau tests/acceptance/c0191/boundcmd.spec.luau tests/acceptance/c0191/hooks.spec.luau` (from `z-nile/`): 24 passed, 0 failed.
- `./zn check c0585`: 5/5 criteria passed.
- `z-nile/check.sh --affected` (log `.cache/R0278-review2-gate.log`): 1261 passed, 1 failed, exit 125, `bounded: stopped at the CPU limit (--cpu 1800 s, used 3113.2 s)`, the same session CPU cap round 1 hit. The failure was c0522/cmd-dispatch:374 (`go test ./cmd/zn` not ok). `go test ./cmd/zn` with the spec's skips under `./zn run --time 900`: `ok znile/cmd/zn 48.983s`; `lune run tests/run -- tests/acceptance/c0522/cmd-dispatch.spec.luau` alone: 1 passed, 0 failed. No `./cmd/zn` test names the runner's caps (grep for 3600, 129600, MaxTime, MaxTimeout: none). The failure is the cap, not the diff. The gate selected and passed f0480/payload-cmds and tooling/boundcmd-cap.
- Each boundcmd-cap payload piped to `z-nile/guard-bash`: `while` gives `(loop)` with the `while` text, `tail -f` gives `(follow)`, `for ((;;))` gives the `for ((;;))` loop text, `npm start` in the background gives the unbounded-background text, and `sleep 1 &` gives the `&` job text. Each case reaches its own refusal, so the four mutants recorded as killed can fail there.
- `grep -rnE '1\.\.3600|up to 3600|at most an hour'` over every project's tests/, z-nile/engine, go, lib, skills and AGENTS.md: only the `--cpu ... 1..3600` pins (c0521/run-cmd:90-91, c0191/bounded:280, run_test.go:62-63), which are still true. No `129600` left in engine/*.luau apart from the constant.
- `./zn lessons --check`: ok. `./zn approve c0585 --check`: "contract changed since approval: design", as the refute says. This is the owner's step, not a finding.

## Round 1 answers
- final-review-001 F1 (fixed, accepted): payload-cmds.spec:88 now names `--time must be 1..129600` and still pins exit 2 and `usage:`. The spec passes (2/2) and is on the `Overrides:` line (c0585.md:145), with its own Regression guard bullet (:143) and a Verification log deviation. Being in the diff, it is now selected by `--affected`, so trace AC5's "run by the gate" holds. The grep finds no other pin of the old cap.
- final-review-001 F2 (fixed, accepted): one `RUN_MAX_TIME` constant (boundcmd.luau:24) feeds all five texts, and the wording is unchanged (c0191/hooks and boundcmd pass). tooling/boundcmd-cap.spec drives all five refusal classes, each confirmed above to reach its own text, and compares the result with `./zn run --time 0`'s refusal, which comes from bounded.pl's `MAX_TIME`. That means a cap changed on one side only fails the spec. Its watch file names boundcmd.luau, guard-bash.luau, bounded.pl and `zn`. It writes only `z-nile/.cache/boundcmd-cap`. mutants.md has the four new rows.
- final-review-001 F3 (fixed by observation, accepted): E6 ran Claude Code 2.1.345 with `BASH_MAX_TIMEOUT_MS` unset. A background call with `timeout: 7200001` was cut to 2h, `7200000` was accepted, and a 660 s sleep under it exited 0. So the documented arm and its stated reason ("Claude Code's limit on a background command") match what was seen. The observation was headless `claude -p`, but that is the same Bash tool and the same background limit, and the record says so. G3's aside that the default 600000 ms "would stop the arm after 10 minutes" stays unobserved. The arm always passes `timeout: 7200000`, so nothing depends on it, and I raise nothing.
- final-review-001 F4 (fixed, accepted): two R5 rows were added. go-runner.spec's `--cpu 7200` refusal (:82) and its `{"7200", 3600}` omitted-cpu case (:70) kill `limit = MaxTime` for `--cpu` and `cpuVal = timeVal`, as run.go:101-104 and :129 show.

### F1 [low] harvest.md records final-review-001 F1 as a one-off, though round 1 named the existing lesson it repeats
Where: `.trackers/z-nile/rafts/active/R0278/harvest.md:2`; final-review-001 F1's `Lesson: zz-test/no-change-claims-check-behaviour-not-the-raft-diff`
Evidence: the entry reads `- final-review-001 F1 (erred z-design): one-off: E3's candidate specs were picked by hand ...`. Round 1 found that this mistake (an override set chosen by hand instead of derived from what reads the changed text) repeats zz-test/no-change-claims-check-behaviour-not-the-raft-diff, which f0203's harvest also cites. Because the entry is a one-off, R0278 does not count as another item where that lesson's mistake recurred. harvest.md was written after round 1, which therefore could not have seen it.
Critique: a recurrence filed as a one-off makes a lesson that keeps being missed look rarer than it is. That hides the signal that its `check` question isn't being asked at design time. The tempting fix is to cite the lesson id instead of `one-off`.
Consequences: citing the lesson is the whole fix. `./zn lessons --check` accepts an entry that names an existing lesson, and the step group `(erred z-design)` stays as it is.
Recommendation: change the entry to `- final-review-001 F1 (erred z-design): zz-test/no-change-claims-check-behaviour-not-the-raft-diff`, and rerun `./zn lessons --check`.
Erred: zz-execute
Upstream: none

## Code checks
- **Correctness**: the changed lines are the constant, its five uses, payload-cmds:88 and the new spec. The checks above run them all. The affected gate's only failure is the session's CPU cap, and that spec passes alone. Round 1's correctness of the runner and arm is untouched: bounded.pl, run.go, proc/bounded.go and the docs are unchanged since 9fceabeac apart from the merge.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` over `.trackers/**/check.sh` and `.trackers/**/acceptance/**` lists only `A .../c0585/acceptance/watch.txt`, the file finish generates (zz-review/finish-watch-is-generated). Pass.
- **Weak tests**: boundcmd-cap checks each refusal against the runner's live cap, not a literal, so it has no wall-clock or random dependence. It has no explicit negative for `up to 3600`, but with one constant and the positive match that adds nothing. Pass.
- **Design adherence**: the deviations (seventh override, constant, new spec) are recorded in the Verification log with their reasons. Pass.
- **Architecture rules**: the constant is module-local and adds no require. The tooling spec has its watch file. Pass.
- **Performance**: the hook only interpolates a constant. The spec runs the hook and the runner five times each (about 0.3 s). Pass.
- **Judged criteria**: none.
- **Repository safety**: boundcmd-cap writes only `z-nile/.cache/boundcmd-cap`, runs a refused `./zn run --time 0`, and pipes payloads into the hook. E6 ran under `./zn run --time 1000` in a `$TMPDIR` directory. No guard file is touched. Pass.
- **Everything in the first round**: round 2 checks the answers. F1 above is the only defect in them.
- **Lessons**: `./zn lessons --check` passes. The harvest lines copy each finding's Erred/Upstream. F1 above covers the one line that should cite a lesson.
- **Ruling line**: none added.
- **Bounded commands**: E6, the mutant runs and this review's probes ran under `./zn run`. Nothing in the diff starts an unbounded process.
- **Regressions and the Overrides check**: seven overrides are named and narrowed, and the grep shows no other pin. Pass.
- **Mutants**: R1 to R11, plus the two new R5 rows and the four new R6 rows, are all killed. Each new R6 case reaches its own text. Pass.
- **Comprehension goldfish**: the answers left the c0560 rules, the non-goals, `--cpu` at 3600 and the arm's text unchanged. Pass.
- **Evidence verification**: the refute's runs match this review's (payload-cmds 2/2, boundcmd-cap 5/5, `./zn check` 5/5). The author's affected 1241/0 at 5be0f32a1 could not be reproduced in this session because of its CPU cap. The rerun of the one spec that failed passed.
- **Code simplification**: the constant removes the five duplicated numbers. Nothing else.

## Design (no design review ran)
Round 1 judged c0585's design. The answers add E6 (the host's limit, now observed) and the seventh override, and neither changes the scope. The ticket needs no higher level.

## Judged criteria (final mode)
- none: the ticket has no Judged or Observed criterion.

Verdict: approve
