# Review 001: R0277 (final mode)
Inputs: HEAD 8b5eba1d9 (layer `R0277/1/c0581`, implementation commit e238954d6) against origin/main 981470055 (`git diff origin/main...HEAD`); c0581.md, its `check.sh`, the six acceptance specs, `mutants.md`, `guesses.md`, both `harvest.md` files, design-review-001 to 003 and their refutes, `./zn capture c0581`; `trace.md` as filled by this review. Reviewer model claude-fable-5-2; the build ran on claude-opus-5-5 (the dispatch record).

Checks run by this review:
- `z-nile/check.sh --affected` on the stack: `2478 passed, 0 failed, 396 spec files`, `GATE PASSED (affected)`, with the static and Go stages.
- `./zn check c0581`: 8/8 criteria PASS.
- `./zn trace R0277 --check`: `ok: R0277`, no stale line.
- Probes in a throwaway `git clone` of this worktree under `$TMPDIR` whose `origin/main` was set to the branch head, so it carries the switch (removed afterwards). Every run there used the real runner. The results are in F1, F4, F5 and F7.

## Findings

### F1 [medium] A selected `tests/` path that names no file is reported SKIP and the run passes
Where: `z-nile/tests/lib/suspend.luau:134` (the skip test reads the path's text only), `z-nile/tests/run.luau:355-392` (the runner prints SKIP and exits 0 without looking for the file); c0581.md R6.
Evidence: in the clone with a suspended `origin/main`, `cd z-nile && lune run tests/run -- tests/tooling/no-such-file.spec.luau` prints `SKIP tests/tooling/no-such-file.spec.luau: z-nile Luau specs are suspended (origin/main:z-nile/settings.toml)`, `0 passed, 0 failed, 0 spec files`, and exits 0. The same command with `ZN_LUAU_SPECS=run` prints `FAIL tests/tooling/no-such-file.spec.luau: could not load spec` and exits 1, which is what it does on main today. Through `lune run z-nile/specs -- run --project z-nile --out <file> -- tests/tooling/no-such-file.spec.luau` the run exits 0 and the results file gains the path with no case.
Critique: the owner ruled that the suite specs a ticket's `check.sh` names skip like the rest (round 2 Q3). A path that is no file is not a suite spec. Today a `check.sh` line with a mistyped path, or one that names a tooling spec the executor has not written yet, fails. After this lands it prints PASS, and the spec that catches such names (`tests/acceptance/c0120/check-paths.spec.luau`, which was red on main for exactly this on 2026-12-08) is itself an unchanged suite spec and skips. The design says every unreadable input runs everything (R1, R2, R7); this one input skips. The tempting fix is an existence test inside `suspend.partition`, which would turn the sequestered AC1 cases red (their paths are made up) and would make the pure module read the disk.
Consequences: the test has to sit at the runner's edge. A path the runner hands on to its child is then loaded and fails as today, with a `loaded = false` record under `PICKMAN_RESULTS`, so `z-nile/specs` fails it too. A spec the branch deleted is already in the changed set and already fails this way. R6 gains one clause, and zz-test's paragraph one sentence.
Recommendation: the runner never skips a selected path that is not a file: it passes the set of missing paths to `suspend.partition` as an optional input (absent in AC1's cases, so they stay green) or moves them from `skip` to `run` in input order before it prints. Cases in a tooling spec, in a fixture whose `origin/main` suspends: a missing `tests/` path alone exits non-zero with a FAIL line and no SKIP line; a missing path beside an unchanged existing spec fails while the existing one still skips; a pure case for the new input. One `mutants.md` row. Record the R6 clause as a deviation in the issue's Design.
Lesson: zz-test/no-vacuous-pass
Erred: z-design
Upstream: zz-review

### F2 [medium] After a push that did not land, the second repair pass judges the first pass's own commit
Where: `z-nile/engine/watchcmd.luau:1164-1188` (`runOnce`), `:1005-1029` (`repairRed`), `:1041-1063` (`pushMain`); c0581.md R19 ("both of its `applyRepairs` calls").
Evidence: `pushMain` returns false in three ways (the fetch failed, the rebase conflicted and was aborted, the second push was rejected). In all three HEAD still holds the first pass's commit, so the comment at `:1176` ("re-apply against its tree, which is now HEAD") is not true. The second `repairRed` then reads that commit:
- The first pass wrote `suite-red`. Main moved during the suite and the rebase conflicts on `.trackers/next` (any ticket captured meanwhile bumps the same line), or the second push is rejected again. The second pass finds its own unpushed defect with `git grep`, prints `watch-net: the suite failed; defect suite-red is already open`, and returns with exit 0. Nothing reached main and the log says a defect is open.
- The first pass was a pure watch miss (every failing spec extended, a watch-miss defect each, no `suite-red`). In the second pass `extend` returns false for the files it has just extended (`:992-996`), so every spec counts as covered and `writeSuiteRedDefect` writes a defect whose Problem says "Their watch files already covered what landed, so the map is not what missed them". When the next push lands, main gets that defect beside the watch-miss defects for the same specs.
Before this change the second pass always printed `nothing to do`; the new lines give it two wrong answers. No spec reaches this path (`grep -rl "push rejected twice" z-nile/tests` lists only `c0116/docs.spec.luau`, a text check).
Critique: R19 asked for the defect at both repair points without saying what the second one sees. The tempting fix is a flag that tells the second pass what the first one wrote, which keeps the wrong base and adds state.
Consequences: making the comment true fixes both answers and also the old silent drop of a watch-miss repair on this path, which changes what that path prints. No promoted spec pins that output, so `Overrides: none` holds; the author confirms it with `lune run z-nile/affected -- z-nile/engine/watchcmd.luau` and a grep of `tests/acceptance`. The reset is in the net's own standing worktree, which holds nothing but the net's commit. A fetch that fails has no main to re-apply against and must fail the net.
Recommendation: after `pushMain` returns false, fetch `origin main` (failing the net when that fails), reset the net's worktree to `origin/main`, and only then run the second `repairRed`, commit and push once; `push rejected twice` stays the last error. Cases in `z-nile/tests/tooling/watch-map.spec.luau`, with a stub `check.sh` that pushes a `.trackers/next` bump to the fixture's origin from a second clone before it prints its FAIL line: a covered red ends with one `suite-red` defect on `origin/main`, carrying an id from the moved counter, and no "already open" line; a pure watch miss ends with the watch file extended and its watch-miss defect on `origin/main` and no `suite-red`. Two `mutants.md` rows (the reset; the failed fetch).
Erred: z-design
Upstream: zz-review

### F3 [medium] The `suite-red` defect names a command that skips the specs it lists
Where: `z-nile/engine/watchcmd.luau:957-969` (`command = "z-nile/check.sh --full"`, used for the defect's AC1, its Test plan and its `check.sh` label); the same holds for the slow tier's defect at `:940-952` once this lands.
Evidence: the net found the red with `ZN_LUAU_SPECS=run` (`:1144`). The defect it writes says `AC1: z-nile/check.sh --full passes` and gives `z-nile/check.sh --full` as its Test plan. On any branch, while the switch is on main, that command reports the listed specs as SKIP unless the branch changed the spec files themselves (zz-test's `--full` row in this diff says so). A fix in the source leaves the specs unchanged, so the defect's own stated check passes before and after the fix.
Critique: R19 exists so that a landed change that broke a skipped spec becomes a tracked item. The item it creates points its reader at the one command that cannot see the red. The tempting fix is a note in zz-test only; the person or agent who takes the defect reads the defect.
Consequences: with the override in the command the text is still right after the owner ends the suspension (any non-empty value runs what it is given). The slow tier's defect has the same trap from the day this lands and shares the writer, so it takes the same change. No spec pins either defect's command text (`grep -rn "check.sh --slow passes" z-nile/tests` finds nothing), so no override is needed. R19's Problem sentence (`z-nile/check.sh --full failed on <head>`) stays as written.
Recommendation: both red defects name the command as the net ran it, `ZN_LUAU_SPECS=run z-nile/check.sh --full` and `ZN_LUAU_SPECS=run z-nile/check.sh --slow`, in AC1, the Test plan and the `check.sh` label; the Problem keeps its first sentence and gains one saying the net ran it with `ZN_LUAU_SPECS=run` and that without it the gate reports these specs SKIP while they are suspended. zz-test's net paragraph says the same in one clause. `watch-map.spec.luau`'s suite-red and slow-tier cases assert the command text; one `mutants.md` row.
Erred: zz-execute
Upstream: z-design

### F4 [medium] R5 is pinned on an input of the pure rule that the runner never passes
Where: `z-nile/tests/run.luau:338` (the runner's own `parsed.traceOut ~= nil` test) and `:361` (`traceOut = false`, a constant); `mutants.md` row R5; c0581.md Test plan (R5 only under AC1).
Evidence: with the line `or parsed.traceOut ~= nil` deleted from `partitionRun`, `acceptance/suspend.spec.luau`, `acceptance/runner-suspended.spec.luau`, `tests/tooling/runner-children-env.spec.luau`, `tests/tooling/trace-out-cache.spec.luau` and `tests/tooling/spectrace.spec.luau` all pass (`26 passed, 0 failed, 5 spec files`, cache off). With that edit a `--trace-out` run is partitioned, so `lune run z-nile/watch-trace` would rewrite watch files from a trace in which the unchanged suite specs never ran. The row in `mutants.md` kills a mutant of `suspend.partition`'s `traceOut` test, which production never reaches because the runner always passes `false`.
Critique: the rule is decided in the runner and tested in the library. `Input.home` and `Input.env` are decided twice as well, but there the runner passes the real value, so either test holds the rule; for `traceOut` only the runner's does. The tempting fix is a second `mutants.md` row with no case behind it.
Consequences: passing the real value makes the library's test live, and the runner's early return then only saves the git reads. The sequestered AC1 cases keep passing (they set `traceOut` themselves). The new case needs a fixture whose `origin/main` suspends, which `runner-children-env.spec.luau` does not have yet (it has no origin), so that fixture gains one or the case goes into a new tooling spec built like AC2's.
Recommendation: the runner passes `traceOut = parsed.traceOut ~= nil` (and keeps passing `env = override`) to `suspend.partition`. One end-to-end case in a tooling spec: in a suspended fixture, `lune run tests/run -- --trace-out .cache/<file> tests/old.spec.luau` runs `old` (it fails with `ran old`, no SKIP line). `mutants.md` gains the runner-site row for R5 (the runner passes `false`), killed by that case.
Lesson: zz-test/pin-fail-safes-where-they-act
Erred: zz-execute
Upstream: z-design

### F5 [medium] Three more plausible mutants survive every spec, one of them a whole way of R19's "covered"
Where: `mutants.md` (rows R10, R12, R19); `z-nile/engine/watchcmd.luau:986`; `z-nile/tests/run.luau:394-411` and `:487`, `:776`, `:1098`.
Evidence, each applied alone in the clone and run with the cache off:
- R19, "no landed source reaches it": with `table.insert(covered, spec)` deleted at `watchcmd.luau:986`, `acceptance/watch-net-red.spec.luau`, `tests/tooling/watch-map.spec.luau`, `tests/tooling/watchcmd-multi.spec.luau` and `tests/acceptance/c0278/readers.spec.luau` pass (`31 passed, 0 failed, 4 spec files`). Every red world in the specs lands `pickman/src/Plant.luau` for a pickman spec, so the `#sources == 0` branch never runs. This is one of the three ways design-review-002 F3 had R19 spell out.
- R10, "its arguments that are not spec paths": with the child given none of the parent's flags, `acceptance/suspend.spec.luau`, `acceptance/runner-suspended.spec.luau` and `tests/tooling/runner-children-env.spec.luau` pass (`22 passed, 0 failed, 3 spec files`). No case has a flag whose loss changes what the child does.
- R12: the row removes all four env tables at once. Removed one at a time, the cache child's (`:776`), the worker's (`:1098`) and the measurement wrapper's (`:487`) each survive `runner-children-env.spec.luau` and `runner-suspended.spec.luau` (`13 passed, 0 failed, 2 spec files` each); only the browser-guard child's is killed. In the spec's three runs the guard child always sets the variable first, so the other three tables are never the one that matters. The Test plan promised the four tables as mutants.
Critique: the first is a behaviour nobody tests; the other two are rules whose tests cannot tell the code from a simpler one. The tempting fix is rows without cases.
Consequences: the R19 case needs a red spec whose suite no landed commit touches (a landed file of another project only). For R10 the one flag with an observable effect on a child that is given its files by name is `--require-assertions` (`--slow` and `--exclude-slow` are applied before the partition), so its case is a changed spec with a case that asserts nothing. For R12 a table is pinned only by a run where it is the first setter: measured with a live guard and the cache on (cache child), the same with the cache off and `--jobs 2` (worker), unmeasured with a live guard (wrapper).
Recommendation: add the three cases to the tooling specs (`watch-map.spec.luau` for R19; the runner fixtures for R10 and R12) and their rows to `mutants.md`, one row per R12 table. Where the author can show a table cannot be the first setter on any path a person or the gate can start, the row says so as an equivalent mutant with that reasoning, and no case is owed for it.
Erred: zz-execute
Upstream: z-design

### F6 [low] The committed settings file changes one default of `zn init` in this repository, unsaid
Where: `z-nile/settings.toml` (new); `z-nile/go/internal/setup/setup.go:340-361`; c0581.md "Facts the design rests on" and E4.
Evidence: with no settings file, `buildStateWithOrigin` takes the branch at `:347-349` and sets `Gitignore = true` for this repository. With the committed file it takes the loaded branch (`:340-345`) and `Gitignore` is false, because the file has no `gitignore` key. A rerun of `zn init` that accepts the defaults then writes `gitignore = false` into the file and puts the ignore lines in `.git/info/exclude`. The mode, the project and the test command come out the same as before (the root has no manifest to detect a command from).
Critique: the file's text is the owner's and AC7 pins it, so nothing here should change it. The consequence belongs beside E4, which lists who reads the file and does not say what setup now loads from it.
Consequences: none.
Recommendation: one line under "Consequences named" (or the Verification log): rerunning `zn init` here now starts from `gitignore = false` until the owner sets it.
Erred: z-design
Upstream: none

### F7 [low] The Verification log marks E8 passed without the condition E8 names
Where: c0581.md:253 against E8 (c0581.md:186).
Evidence: E8's pass is "each is green in the execution's affected run with a prototype whose fixture origin carries the switch". The log says the run was "unsuspended (`origin/main` has no switch)". That holds E8's condition for the fixtures that copy the tooling (they commit the copied `z-nile/settings.toml` to their own main) but not for the eight specs that `git clone` the repository, whose `origin/main` is the real main. This review ran E8's 23 specs in the clone with a switch-carrying `origin/main` and `main`, started as the net starts them (`ZN_LUAU_SPECS=run`): 22 pass; `tests/acceptance/c0120/finished.spec.luau` fails one case there with and without the switch (the clone's layout, not the suspension; it passes in this worktree's gate).
Critique: the claim is true in effect, and the log's own words show it was not what E8 asked.
Consequences: none.
Recommendation: amend the log line to say which fixtures carried the switch in the build's run, and cite this review's run for the clone specs.
Erred: zz-execute
Upstream: none

## Trace verification
`trace.md` is filled: every claim cites its design lines, its test (`check.sh` lines and acceptance cases that are green in `results.txt`) and its code; the nine source files each name their claims. `./zn trace R0277 --check` passes with no stale line. AC3 pins an absence in an unchanged file, so its code cell cites the runner line that reads the variable. The two `none` rows (the empty Judged and Observed lists) are marked vacuous, as earlier traces do. Substance: each cited section answers its claim and each cited case can fail, with the limits F4 and F5 name. Nothing in the diff is outside the claims: the two new tooling specs, the `watch-map.spec.luau` cases and the watch files are the Test plan's last bullet and `mutants.md`.

## Code checks (`git diff origin/main...HEAD`)
1. Correctness: F1, F2. The gate and the ticket's checks pass (above). Read and found sound: the switch is read with `git show origin/main:` only; every failed git read runs everything; the partition runs once, before the wrapper, the queue and the jail; the child gets its files by name; skip records merge into the child's results file by write-and-rename, and `z-nile/specs` checks every field of what it reads back; a skipped spec's earlier green cases leave `results.txt` (probed: the design says so). Under `z-nile/lib/ac.sh`'s fence the four git reads work (probed), so E7 holds.
2. Sequestration: the diff lists one line, `A .trackers/z-nile/issues/active/c0581/acceptance/watch.txt`, the file `./zn finish` generates; its nine paths are the layer's nine source files. No `check.sh` or spec changed (zz-review/finish-watch-is-generated).
3. Weak tests: F4, F5. AC4 cannot fail on its own once R12 holds; the build found that and added a case that starts the net without the variable. AC6's first case returns early when the file is absent, by design.
4. Design adherence: the code follows R1 to R19 and the eight steps. Deviations, none of which drops an outcome and none recorded: the child's stdio is `forward`, not inherited (output still streams); the red-defect writer also varies the Non-goals, Solution and Touched lines; `traceOut` is a constant (F4).
5. Architecture rules: `suspend.luau` requires only `@lune/serde` and reads nothing; the reads are at the runner's edge; one Luau reader of the switch and one Go reader; `watchcmd.luau` gains `./store` with no cycle (`c0441/split-layout` is green in the gate). The guard configuration is read from `origin/main`. F1 is the one input that fails open.
6. Performance: one `git show` per outermost z-nile run, three more git reads only while suspended, `parseArgs` twice in an unmeasured run. Nothing per spec.
7. Judged criteria: none.
8. Repository safety: the new specs change only fixtures under `$TMPDIR` or `.cache`, with their own repositories and `@example.invalid` identities; no `PICKMAN_TEST_*` or `PICKMAN_FENCE_*` variable is set; no guard is weakened (`light.PROTECTED.files` gains two paths). The one new read-back of a file a jailed spec can write is the runner's merge of skip records, which goes back into the same `.cache` file that `z-nile/specs` validates. `check.sh`'s own commands are a `bash -c` test and a `diff`.
9. Everything in the first round: the findings above are all of them.
10. Lessons: the diff adds no lesson file. The raft's three harvest notes are well formed; the one that cites a lesson cites `z-design/a-changed-runner-is-run-nested-in-prep` (`when: design`). `./zn lessons --check` passes.
11a. Ruling line: the diff adds no `shipped:` or `Ruled (user, …)` line (the only matches are case names in `results.txt`).
11. Bounded commands: nothing in the diff starts a process that nothing stops; `check.sh` reaches specs only through `tests/run`. `mutants.md` says its driver ran under `./zn run --time`.
12. Regressions and overrides: `Overrides: none`, and the diff changes no promoted acceptance spec (`git diff --name-only origin/main...HEAD -- z-nile/tests/acceptance` is empty). The one changed tooling spec is named in the Regression guard. E8 after landing: F7's run.
13. Mutants: F4, F5. The other rows name cases that fail on an assertion for the mutant given.
14. Comprehension: one implementation commit; every Scope decision and both owner rounds are met in the code.
15. Evidence: F7. The log's finish line says `398 spec files`; this review's gate ran 396 with the same 2478 cases, not chased. The mutant driver is in `.cache` and was not rerun; this review ran its own.
16. Simplification: the duplicated decision in F4 is the one thing to remove.

## The design
c0581 is `risk: risky` with design-review-003 approving and the owner's approval of 2026-12-10, so no design is judged here for the first time and no `Level:` line is owed. Scope against the capture: the Problem and Solution only gained decisions and detail, and every captured outcome has a Checked criterion.

## Judged criteria (final mode)
- none: the ticket has no Judged criterion.

Verdict: changes
