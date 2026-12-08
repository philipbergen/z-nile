# Review 002: R0248 (final mode)
Inputs: branch `R0248/1/c0441` at 03bca20dd (the trace skeleton; the layer is caa126d03), merge base ed79a0ad0, `git diff origin/main...HEAD` after `git fetch origin main` (375 files, +27589 / -10922), the round-1 answer `git diff fe4cfe72e caa126d03` (38 files: the fix commits 72b494140 and 647a4496b and two follow-ups, squashed by `./zn finish` into caa126d03), `final-review-001.md`, `final-refute-001.md`, `.trackers/z-nile/issues/active/c0441/` (document, `guesses.md`, `mutants.md`, `harvest.md`), `.trackers/z-nile/rafts/active/R0248/` (`R0248.md`, `harvest.md`, `trace.md`), the zz-test skill.

Round 2 of a `risk: risky` raft (code maximum 3). It checks the answers to final-review-001 and the lines they touched. No finding was refuted: all four were answered `fixed`.

What was run for this round:
- `z-nile/check.sh --affected`: GATE PASSED, 428 spec files (71 from the pass cache, 357 executed), 2743 passed, 0 failed, 445 s; the static stages and `engine locals` clean. The three specs the answer added or changed ran: `gate-engine-guards` 6 passed, `watchcmd-multi` 1 passed, `watchrewrite` 5 passed.
- `./zn check c0441`: 8/8 criteria passed.
- `./zn trace R0248 --check`: `ok: R0248` after the table was filled. No stale line.
- `./zn run --time 120 -- lune run z-nile/watch-check`: exit 0.
- Ten mutants in a throwaway `git clone --no-hardlinks --depth 1` of the branch under `$TMPDIR` (removed afterwards), one bounded run (`./zn run --time 1500`), each spec run from the clone's `z-nile/` with `ZN_SPEC_CACHE=off`. The three specs pass unmutated there. Results are under F1 and F2 below.
- `./zn run --time 60 -- lune run z-nile/affected -- z-nile/engine/<module>.luau` for twelve modules. Results are under F3 below.

## Answers to final-review-001

- **F1 (fixed, accepted).** `z-nile/tests/tooling/gate-engine-guards.spec.luau` runs a copy of the real `z-nile/check.sh` (with `par.sh` and `fence.sh`) in `z-nile/.cache/c0441-gate-guards/<case>` with stand-in `lune`, `stylua`, `selene`, `luau-lsp` and `zn`, and asserts what the stand-in `lune` received. Both of round 1's mutants now die:
  - the stage replaced by `:` fails at `gate-engine-guards.spec:164` (expected 1 call, got 0) and `:177` (the red count no longer fails the gate);
  - `== yes` flipped to `== never` fails at `:192` and `:201`.
  Three more: the de-duplication test dropped fails at `:192` (`architecture.spec.luau` handed over twice); the injection always on fails at `:214`; `picked z-nile` dropped from the stage fails at `:170` (the `--project other` run called it). `mutants.md` R25 to R29 name these and match what I saw. The sequestered `local-limit.spec.luau` is unchanged. I read the fixture path by path: the inner gate (`ZN_MEASURED=1`) runs no git, its `./zn` is a stand-in, the definitions file is present so nothing is downloaded, the fence finds no registry in the copy and writes only the copy's own `.cache` sentinel, and every write is below `z-nile/.cache/c0441-gate-guards`, which the last case removes. The case reads no host marker, so it tests the same thing jailed or not.
- **F2 (fixed, accepted).** `watchrewrite.filterMultiCmdSources` (`z-nile/lib/watchrewrite.luau:202-239`) takes the number of modules under `z-nile/engine/cmd/` and returns every source when `cmdCount * 2 <= totalCmds`; `watchcmd.capture` (`z-nile/engine/watchcmd.luau:184-218`) counts them in the `graph.listLuau` walk it already made. Mutants: the clause dropped fails at `watchrewrite.spec:248` and `watchcmd-multi.spec:73`; `<=` made `<` fails at `watchrewrite.spec:248` (the 3-of-6 case); the bound made a quarter fails at `watchrewrite.spec:248`; `capture` passing `0` for the total fails at `watchcmd-multi.spec:73`; the filter never applying fails at `watchrewrite.spec:233` and `watchcmd-multi.spec:82`. So both sides of the bound are pinned in the pure function and through `capture`. With no module found the total is 0 and the filter applies, which is the behaviour before the fix, not a wider one. zz-test's Capture bullet states the exception. The Design's section 4C still says "more than one"; the change is recorded as guess G7 and in the Verification log, which is where a build deviation belongs. This layer touches all 62 command modules, so its own `./zn finish` still filters (the tooling watch files the answer rewrote gained only the six comment-edited engine modules, no command module).
- **F3 (fixed, accepted).** The three watch files gained exactly the 80 files this raft added under `z-nile/engine/` (compared with `diff` against `git diff --name-status origin/main...HEAD -- z-nile/engine`, status `A`), lost nothing, still name `main.luau`, and are sorted. That is narrower than round 1's recommendation (every engine file) and the reason holds: before the split these folders were selected by edits to what `main.luau` held and by nothing else, and those 80 files are where that code went (guess G8). Measured: `cmd/promote-check`, `cmd/find`, `cmd/audit`, `cmd/list`, `cmd/new`, `cmd/lessons`, `cmd/board`, `cmd/done`, `cmd/busy` and `promoted` each select all 35 specs of the three folders. One figure in the refutation is wrong and changes nothing: it calls `find` (133) the largest selection, and I measured `cmd/new` at 153 and `cmd/done` at 147, of `main.luau`'s 352. AC6's bound is half of that, 176, and its four modules stay under it (`done` 147, `lessons` 100, `board` 94, `busy` 68); AC6 passes.
- **F4 (fixed, accepted, with F1 below).** The six comments name the command module that requires each file (checked: `cmd/approve.luau` requires `../approvewalk`, `cmd/doctor.luau` `../doctor`, `cmd/idea.luau` `../idea`, `cmd/reap.luau` `../reap`, `cmd/list.luau` `../tributaries`). `git grep "main\.luau" -- z-nile/engine z-nile/lib` now lists only the "split from" header lines and `watchrewrite`'s own constant. zz-test's Capture bullet names both writers. The sentence it added about the other two is not accurate: F1.

### F1 [low] zz-test now says `./zn commit`'s upkeep only renames or adds paths; it also removes them
Where: `z-nile/skills/zz-test/SKILL.md:64` (the sentence the F4 answer added); `z-nile/skills/zz-test/SKILL.md:62`; `z-nile/lib/watch.luau:284-286`.
Evidence: line 64 reads "`./zn commit`'s upkeep and the net's repairs only rename or add paths". Line 62, two bullets up, reads "`./zn commit` rewrites a watch file when the commit renames or deletes a path it names", and `watch.rewrite` drops every path in `deletes` (`if not deletes[p] then`). Upkeep renames and removes; the net adds.
Critique: the sentence was written to say that neither of the two narrows a watch on its own judgement, which is true, but as worded it tells a reader that a deleted source file stays in the watch files, and the next bullet's reader is told the opposite. The tempting fix is to delete the clause, which loses the point round 1's F4 asked for (who writes a watch file).
Consequences: none. No spec pins this sentence (`git grep -n "only rename" -- z-nile/tests .trackers/z-nile/issues/active/c0441/acceptance` prints nothing).
Recommendation: reword the clause to what each does: "`./zn commit`'s upkeep only renames or removes the paths its commit renamed or deleted, and the net's repairs only add paths".
Erred: zz-execute
Upstream: none

## Code checks
Round 1 applied every check to the whole stack. This round applies them to the answer diff.
- **Correctness**: the bound, the count and the fixture gate were read line by line and run (the mutants above). The three watch files are the earlier lists plus the 80 added files. Finding: none beyond F1's wording.
- **Sequestration**: the check lists one line, `A .trackers/z-nile/issues/active/c0441/acceptance/watch.txt`, the file `./zn finish` generates. It equals the layer's changed source files (compared with `diff`); it gained the six comment-edited modules. No acceptance spec and no `check.sh` changed.
- **Weak tests**: the new and changed cases assert what a stand-in received or what a file holds after a fixture run, each has a negative side (not called for another project, selection unchanged when the engine is untouched, both modules kept below the bound), and none reads a clock. Each of the ten mutants fails on an assertion.
- **Design adherence**: two deviations, both recorded with a reason: the filter's bound (G7) and what the three waived watch files hold (G8). Neither drops an outcome the Problem asks for.
- **Architecture rules**: `watchrewrite` stays pure (the count is passed in; the walk is `watchcmd`'s). No new require.
- **Performance**: `capture` counts inside a walk it already made, and only when a layer touches more than one command module. A command edit selects the three folders' 13 fast specs again, as before the split.
- **Judged criteria**: none to rule on.
- **Repository safety**: the "Caught only by review" list, for the one new spec. The orchestrator: no new read-back. Linux: every write of `gate-engine-guards.spec.luau` and of the gate copy it runs is below `z-nile/.cache/c0441-gate-guards`, and the copy runs no git. `check.sh` files' own commands: `z-nile/check.sh` and c0441's `check.sh` are unchanged by the answer. Work handed outside the jail: none. No guard file is in the answer diff.
- **Everything in the first round**: nothing was held back; F1 is in a sentence the answer wrote.
- **Lessons**: the harvest's four lines match round 1's `Erred:` and `Upstream:` lines. F1's lesson (`zz-test/source-text-pins-read-the-code`) gained a note that names the fixture-gate form and asks a question another raft could fail; F2 to F4 are `one-off`, which is right for each. `./zn lessons --check` passes inside AC3.
- **Ruling line**: the diff adds no `shipped:` line and no `Ruled (user, …)` line outside the quoted review text.
- **Bounded commands**: the new spec starts only the fixture gate, whose tools are stand-ins that exit at once. `mutants.md` says the author's mutant runs went through `./zn run --time 900`. Mine ran through `./zn run`.
- **Regressions and the Overrides check**: the diff still changes the same 13 promoted specs the `Overrides:` list names; the answer changed none of them. AC7 pins them and passes.
- **Mutants**: R25 to R32 are real and killed, and R19 and R22 were rerun against the new bound. Three things are not findings: R19's rule title still says "more than one cmd module" beside a mutation and result that are current; guess G7 says the layer touches "all 67" command modules where there are 62 (the specs' 67 is only an example total); and the stage's `[[ $mode == full ]] ||` arm has no row, which round 1 could have asked for and did not (it matters only for `--full --project <another project>`, where z-nile's engine is not the subject of the run).

No ticket of this raft lacks a passing design review (c0441 has `design-review-003.md`, approve), so there is no design to judge and no `Level:` line.

Trace: I filled `trace.md` for caa126d03 from round 1's rows. Changed cells: `watchcmd.luau:218` and `watchrewrite.luau:202` (the fix moved both lines), AC2's test cell gains two cases of `gate-engine-guards.spec.luau` (lines 174 and 182), and the six comment-edited modules are new source rows under AC1.

## Judged criteria (final mode)
- none: the ticket's Judged list is "None."

Verdict: approve
