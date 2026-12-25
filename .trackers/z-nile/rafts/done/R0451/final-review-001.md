# Review 001: R0451 (final mode)
Inputs: commit `d134556b77554ac2b94baba21df7f3690309feeb` (layer `R0451/1/f0597`, trace skeleton `2542ed3eaf`), base `origin/main` `e725e554e8` / `f2f8ad3abd`; `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0451/{R0451.md,check.sh,handoff.md,trace.md}`; `.trackers/z-nile/issues/active/f0597/{f0597.md,check.sh,guesses.md,mutants.md,harvest.md,results.txt,design-review-003.md,acceptance/plan_acceptance_test.go}`; `taste.md`.

### F1 [high] `./zn plan show` silently returns an empty order with exit 0 for an unknown tributary when `--project` is passed or cwd is inside a project directory
Where: `z-nile/go/internal/cmd/plan/plan.go:154-170`, `z-nile/go/internal/cmd/plan/plan.go:254-279`
Evidence: `resolveProjectForTributary` returns immediately without reading `<root>/tributaries.toml` whenever `projectFlag != ""` (lines 157-163) or `cli.HereDir` resolves a project directory (lines 164-168, e.g. running from `z-nile/`). Unlike `mutateLocal` (line 551), `mutatePublish` (line 592), and `runCheck` (line 328), `runShow` (lines 254-279) never loads `tributaries.toml` or checks `hasTributary(list, trib)`. Running `./zn plan show ghost --project z-nile` or `(cd z-nile && ../zn plan show ghost)` hits `fs.ErrNotExist` in `readPlanFromDisk`, returns `Plan{Order: []}`, prints nothing (or `{"order": []}` with `--json`), and exits 0, whereas `./zn plan show ghost` at the repo root exits 1.
Critique: AC1 requires `./zn plan` (`set`, `add`, `remove`, `move`, and `show`) to reject unknown tributaries with exit 1 naming the file or rule. A typo in a tributary name from inside a project folder or with `--project` silently looks like an empty plan instead of failing closed (`zz-arch` rule 7). The tempting fix is checking `hasTributary` inside `resolveProjectForTributary`, which must also keep `runCheck`'s error message format intact (`<root>/plans/<trib>.toml: tributary <trib> is not defined in tributaries.toml`).
Consequences: Checking `tributaries.toml` in `runShow` makes `show` behave identically from repo root, from a project directory, and with `--project`, and also rejects a malformed `tributaries.toml` or a stale `<root>/plans/<old>.toml` whose tributary was removed from `tributaries.toml` (matching `check`, `audit`, and `G6`).
Recommendation: In `runShow` (`z-nile/go/internal/cmd/plan/plan.go:254-279`), call `loadDefinedTributariesFromDisk(e.RepoRoot, proj.Root)` and return an error naming `proj.Root + "/" + query.TributariesFile` and `trib` when `!hasTributary(list, trib)` (before `readPlanFromDisk`). Add test cases in `z-nile/go/internal/cmd/plan/plan_test.go` verifying that `plan show ghost --project z-nile` and `plan show ghost` with `PWD=<repo>/z-nile` exit 1 naming `ghost` and `tributaries.toml`.
Erred: zz-execute
Upstream: z-design

### F2 [high] `dispatch.pickInTributary` silently drops `--cli` capability filtering on models/session errors and silently ignores extra positional arguments
Where: `z-nile/go/internal/cmd/dispatch/cmd.go:209-233`, `z-nile/go/internal/cmd/dispatch/cmd.go:270-292`
Evidence: In `pickInTributary` (lines 270-291), when `cliName != ""` (from `--cli` or `ZN_CLI`):
1. If `WalkLayersAt`/`d.layers` returns `err != nil`, or `guardutil.Config(layers)` would fail, or `model.SessionModel(...)` returns `serr != nil` or `problem != ""` (for example `./zn dispatch alpha-work --dry-run --cli agy` without `ANTIGRAVITY_CONVERSATION_ID`), lines 284-290 swallow `err`, `serr`, and `problem` and leave `in.Capable == nil`. `work.PickTributaryUnit` treats `in.Capable == nil` as "CLI can deliver every activity", so `dispatch` silently disables the `--cli` filter and offers a unit the CLI cannot deliver — whereas `work next` (`z-nile/go/internal/cmd/work/workerlive.go:142-154`) returns a fail-closed `Capability` when `problem != ""`.
2. In `command` (lines 226-231), matching `verb` against `query.ListTributaries` immediately calls `d.pickInTributary(verb, opts)` without rejecting `len(pos) > 1`, so `./zn dispatch alpha-work unexpected-arg --dry-run` silently ignores `unexpected-arg`.
Critique: Swallowing errors and failing open on a capability guard violates `zz-arch` rule 2 ("errors returned and never swallowed"), `zz-arch` rule 7 ("Guards fail closed"), and AC5 parity with `work next`. Simply returning an error when `len(layers) == 0` would break fixtures that run without `.models.toml` and without `--cli`, so the check must keep `cliName == ""` unfiltered and distinguish a missing `.models.toml` from a parse/config/session error.
Consequences: Returning `err` on `WalkLayersAt`/`d.layers` or `guardutil.Config(layers)` failure, returning `serr` on `SessionModel` error, and setting a fail-closed `&work.Capability{CLI: cliName, Lacks: ...}` (matching `work/workerlive.go:150-154`) when `problem != ""` keeps `dispatch <tributary> --dry-run` in exact parity with `work next <tributary>` for multi-model CLIs like `agy` and fails closed on corrupt `.models.toml`. Rejecting `len(pos) > 1` prevents silent argument dropping.
Recommendation:
1. In `z-nile/go/internal/cmd/dispatch/cmd.go:226-231`, if `len(pos) > 1` when `verb` is a tributary, return `stateutil.CLIFail(usage)`.
2. In `pickInTributary` (`cmd.go:270-291`), when `cliName != ""`: return `err` if `WalkLayersAt`/`d.layers` fails; if `len(layers) > 0`, return `cerr` if `_, cerr := guardutil.Config(layers); cerr != nil`; return `serr` if `model.SessionModel` fails; and if `problem != ""`, assign `in.Capable = &work.Capability{CLI: cliName, Lacks: func(string, string, int) string { return fmt.Sprintf("a session that names its model (%s)", problem) }}` (matching `work/workerlive.go:150-154`).
3. Add unit tests in `z-nile/go/internal/cmd/dispatch/theme_test.go` covering malformed `.models.toml`, `--cli agy` with no session transcript (returns nothing eligible instead of bypassing the filter), and extra positional arguments (`dispatch alpha-work extra --dry-run`).
Erred: zz-execute
Upstream: z-design

### F3 [medium] Promised tests for `Collect`/`CollectHot` plan loading (including the `SessionReader == nil` fallback), `work.Run` malformed-plan exit-1 isolation, guarded non-publish, and board multi-theme/budget cases are missing
Where: `z-nile/go/internal/cmd/work/plan_test.go:1-160`, `z-nile/go/internal/cmd/work/workread.go:1475-1515`, `z-nile/go/internal/cmd/plan/plan_test.go:48-114`, `z-nile/go/internal/cmd/board/plan_test.go:13-78`
Evidence: `f0597.md:261-263` (`## Test plan`) and `design-review-003.md` explicitly committed unit tests for:
1. `work/plan_test.go`: `CollectHot` plan loading, `Collect`/`CollectHot` parity **without `gitx.StartSession`** (the entire `sr == nil` fallback in `workread.go:1475-1515` using `gitx.RunEnv` + `guardutil.BatchBlobs` has zero test coverage across the whole repository — `work/plan_test.go` constructs `Input` structs in memory and never calls `Collect`, `CollectHot`, or `work.Run`), and `work.Run` returning exit 1 on a malformed plan for `work next <tributary>` and `work next <tributary> --optimistic` while `work queue` and `work next <other-tributary>` still exit 0 (`work/cmd.go:464-468`).
2. `plan/plan_test.go`: guarded check runs (`pickman_guarded() -> guarded`) do not publish to `origin/main` (only `PICKMAN_PUBLISH=0` is tested).
3. `board/plan_test.go`: multi-theme rafts and budget-blocked units in `addTributaryFlow` (lines 324-337, 434-436) are untested.
In addition, `work/plan_test.go:138` (`_ = guardutil.Env{}`) and `plan/plan_test.go:170` (`_ = os.RemoveAll(filepath.Join(t.TempDir(), "unused"))`) leave dead statements solely to keep unused imports compiling.
Critique: Untested fallback paths (`workread.go:1475-1515`) and CLI exit-code paths (`work/cmd.go:464-468`) are where regressions hide — especially when `CollectHot` is called without `StartSession` in tests and live handlers.
Consequences: Adding focused fixture tests for `loadPlans` (with and without `gitx.StartSession`), `Collect`/`CollectHot` plan parity, `work.Run` malformed-plan exit-1 + `queue`/sibling-tributary isolation, `plan` under a guarded `fence.sh` stub, and `board` multi-theme raft + budget-blocked eligibility closes every untested branch promised in `## Test plan` with minimal runtime cost.
Recommendation: Add the missing test cases to `z-nile/go/internal/cmd/work/plan_test.go`, `z-nile/go/internal/cmd/plan/plan_test.go`, and `z-nile/go/internal/cmd/board/plan_test.go`, and delete the dead statements and unused imports at `work/plan_test.go:138` and `plan/plan_test.go:170`.
Erred: zz-execute
Upstream: none

### F4 [medium] `decideOnce` prepends `"you hold <R>: name one to resume it."` when `PickTributaryUnit` already picked `<R>` itself to resume
Where: `z-nile/go/internal/cmd/work/workwalk.go:787-793`, `z-nile/go/internal/cmd/work/workwalk.go:855-862`
Evidence: When `in.Author` holds an active raft `R0010` in tributary `alpha` with `Free("R0010", &in) == true` and `ForRaft` returns a resumable action (e.g. `"implement"`), `HeldBy(in)` returns `["R0010"]`, so `prefix` is `"you hold R0010: name one to resume it. "`. `PickTributaryUnit` returns `d = {Raft: "R0010", Action: "implement", ...}`, and `decideOnce` (lines 858-860) prepends `prefix`, producing `R0010: implement - you hold R0010: name one to resume it. ...` and omitting `picker.resume`'s `"Resuming R0010: you hold it and no live session carries it. "` wording (`workwalk.go:914-922`).
Critique: Telling the caller `"you hold R0010: name one to resume it."` on a decision that is already resuming `R0010` contradicts itself and regresses the existing `picker.resume` contract (`workwalk.go:914-922`), which excludes `mine.ID` from `holds` before forming the note and prefixes non-`"done"` resumes with `"Resuming <id>: ..."`.
Consequences: Applying `picker.resume`'s exact `others` filtering and `"Resuming %s: ..."` wording when `PickTributaryUnit` picks an active raft held by `in.Author` keeps resume messages consistent whether a tributary is named or not, and still warns about any *other* rafts in `holds` (e.g. `R0020` held in another tributary).
Recommendation: In `decideOnce` (`z-nile/go/internal/cmd/work/workwalk.go:855-862`), when `d.Raft != ""` and `r := find(in.Rafts, d.Raft); r != nil && r.Where == "active" && r.Holder == in.Author`, filter `d.Raft` out of `holds` before prepending `"you hold ...: name one to resume it. "`, and prepend `fmt.Sprintf("Resuming %s: you hold it and no live session carries it. ", d.Raft)` when `d.Action != "done"`. Add a test case in `z-nile/go/internal/cmd/work/plan_test.go` covering resuming the caller's own active raft in a tributary (both alone and with a second held raft).
Erred: zz-execute
Upstream: none

### F5 [low] Duplicated plan validation and scope helpers, swallowed `os.ReadDir` error in `audit.RunPlans`, and missing `zz-rules` main-checkout list entry
Where: `z-nile/go/internal/cmd/plan/plan.go:599-625`, `z-nile/go/internal/cmd/plan/plan.go:644-665`, `z-nile/go/internal/cmd/dispatch/cmd.go:213-261`, `z-nile/go/internal/cmd/audit/audit.go:867-870`, `z-nile/skills/zz-rules/SKILL.md:54-65`, `z-nile/skills/zz-rules/SKILL.md:185-205`
Evidence:
1. `mutatePublish` (`plan.go:599-625`) inlines a `gopts.ValidatePlan` closure that duplicates `ValidatePlanWithSnapshot` (`plan.go:644-665`); `ValidatePlanWithSnapshot` is called only by `plan_test.go:149-168`, never in production, so the test does not exercise the production closure.
2. `dispatch/cmd.go:213-225` and `246-261` duplicate `projects.Load` + `--project`/`HereDir` scope resolution back-to-back.
3. `audit/audit.go:867-870` ignores all `os.ReadDir(plansDir)` errors instead of skipping only `errors.Is(err, fs.ErrNotExist)` and reporting unreadable/non-directory `plans` errors as `cmd/plan/plan.go:339-344` does.
4. `f0597.md:174` and `zz-arch`'s Usability checklist require adding new main-checkout commands to `z-nile/skills/zz-rules/SKILL.md`'s main-checkout allowed-commands list (lines 54-65) and `## Other commands` (lines 185-205); only the command table row (line 104) was added.
Critique: Duplicated validation closures drift from the tested helper; non-`ErrNotExist` directory errors should not vanish silently; and `zz-rules/SKILL.md` is the authoritative list of commands permitted in the main checkout.
Consequences: Extracting one shared helper called by both `mutatePublish` and `ValidatePlanWithSnapshot`, passing `scope` into `pickInTributary`, checking `errors.Is(err, fs.ErrNotExist)` in `audit.RunPlans`, and listing `plan` in `zz-rules/SKILL.md` simplifies the code and removes drift with zero behavior risk.
Recommendation: Deduplicate `ValidatePlan` in `cmd/plan/plan.go` (so `mutatePublish` calls the same validation function `TestValidatePlanWithSnapshot` tests), pass the resolved `scope` into `pickInTributary` in `dispatch/cmd.go`, report non-`fs.ErrNotExist` `os.ReadDir` errors in `audit.RunPlans`, and add `plan` to `z-nile/skills/zz-rules/SKILL.md`'s main-checkout allowed-commands list and `## Other commands`.
Erred: zz-execute
Upstream: none

## Code checks (final mode)
- **Correctness**: `z-nile/check.sh --affected` passed (145.0s, all Go packages, `repoguards`, `modtest`, `porttest`, `skills --check`, `doctor --parity`); `ZN_PROOF_CACHE=off ./zn check f0597` passed 6/6 criteria; `./zn promote-check R0451` passed (`promote-check OK`). Edge-case audit found F1, F2, and F4.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` returned only `A .trackers/z-nile/issues/active/f0597/acceptance/watch.txt` (generated by `./zn finish`). Neither `check.sh` nor `acceptance/plan_acceptance_test.go` was modified on this branch.
- **Weak tests**: Found F3 (missing `Collect`/`CollectHot` no-session fallback tests, `work.Run` malformed-plan exit-1 tests, guarded non-publish test, board multi-theme/budget tests, and dead unused-import lines).
- **Design adherence**: Core architecture matches `f0597.md`; recorded deviations (`95 -> 96` in `commands_test.go` and `gostatus_test.go`, `golden-board__out.txt`, `live-cli.watch.txt`) are accurate. Gaps recorded in F1, F2, F3, F4, F5.
- **Architecture rules**: `internal/tributaryplan` is pure stdlib + `tomlx`/`store`, acyclic, one reader per format, exported identifiers documented in one line, `gofmt -l` empty, `go vet` clean. Fail-closed / error-return gaps recorded in F1, F2, F5.
- **Performance**: O(U log U) in-memory ranking; zero extra git processes when `gitx.SessionReader` is active; 1 `ls-tree` + 1 `BatchBlobs` in fallback.
- **Judged criteria**: None (`f0597.md:279-280`).
- **Repository safety**: No guard files weakened; no `syscall.Kill` or unguarded group-kills; all tests write only inside `t.TempDir()` / `.cache` fixtures with `@example.invalid` identities; `plan` honors `stateutil.Publishing` (`fence.sh` `pickman_guarded`); `sigguard` and `repoguards` green.
- **Everything in the first round**: Full diff, all tests, and trace audited in round 1.
- **Lessons**: Checked `./zn lessons`; `harvest.md` carries 12 valid design-review entries; `trace.md` follows `zz-review/trace-cells-cite-their-own-proof` and `zz-review/trace-cells-say-when-vacuous` for vacuous AC7/AC8 (`none`).
- **Ruling line**: No `shipped:` or `Ruled (user, ...)` line added in the diff.
- **Bounded commands**: No unbounded processes or detachers added; `mutants.md` and `Verification log` ran under `./zn run --time 240` with `pickman_signal_jail --require`.
- **Overrides**: `Overrides: none`; zero promoted specs under `tests/acceptance/` were edited.
- **Mutants**: `mutants.md` covers all 9 behavioral rules (R1–R9); every named test case exists and asserts on the mutated rule; executed under `pickman_signal_jail --require`.
- **Comprehension goldfish**: Caught dropped design/review commitments in F1, F2, F3, and F5.
- **Evidence verification**: Independently re-ran `z-nile/check.sh --affected`, `ZN_PROOF_CACHE=off ./zn check f0597`, `./zn promote-check R0451`, and `./zn trace R0451 --check`.
- **Code simplification**: Recorded in F5 (`ValidatePlan` duplication in `cmd/plan/plan.go`, scope helper duplication in `dispatch/cmd.go`, dead dummy lines in F3).
- **Avoid list**: Checked `f0597.md` and `z-nile/README.md`; no binding Avoid entry violated.
- **Taste**: Checked `taste.md`; Go tooling, offline/fast read commands, and unblocking-first fallback preserved.
- **Designs nobody reviewed**: `f0597` has passing `design-review-003.md` (`Verdict: approve`); no `Level:` raise needed.

## Judged criteria (final mode)
- none (`f0597.md` lists `### Judged: none`; `AC7` and `AC8` in `trace.md` are vacuous rows derived from the `none` lines under `### Judged` and `### Observed`).

Verdict: changes
