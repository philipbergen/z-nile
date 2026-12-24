# Review 002: R0451 (final mode)
Inputs: commit `339770ef9d77eaef6ba0304c9b80b0145aa1598e` (layer commit `0ca367efc15cd84ce204d88898a137086993d34f` on `R0451/1/f0597`), base `origin/main` `7cc46a884`; diff `d134556b77554ac2b94baba21df7f3690309feeb..0ca367efc15cd84ce204d88898a137086993d34f` and `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0451/{R0451.md,final-review-001.md,final-refute-001.md,trace.md}`; `.trackers/z-nile/issues/active/f0597/{f0597.md,check.sh,mutants.md}`.

## Round 1 resolution check
- **F1 [high] — accepted (fixed in `0ca367efc1`)**: Verified `runShow` in `z-nile/go/internal/cmd/plan/plan.go:273-279` calls `loadDefinedTributariesFromDisk(e.RepoRoot, proj.Root)` and rejects undefined tributaries naming `<root>/tributaries.toml` before calling `readPlanFromDisk`. `TestPlanShowRejectsUnknownTributaryWithScope` (`z-nile/go/internal/cmd/plan/plan_test.go:171-191`) verifies both `--project z-nile` and `ZN_TOP`/`ZN_CWD=z-nile`.
- **F2 [high] — accepted (fixed in `0ca367efc1`)**: Verified `z-nile/go/internal/cmd/dispatch/cmd.go:229-231` rejects `len(pos) > 1` with `stateutil.CLIFail(usage)` for tributary targets, and `pickInTributary` (`cmd.go:274-292`) returns errors from `WalkLayersAt`/`d.layers`, `guardutil.Config(layers)`, and `model.SessionModel`, attaching a fail-closed `&work.Capability` when `problem != ""` (matching `work/workerlive.go:150-154`). `TestDispatchThemeDryRunAndValidation` and `TestDispatchThemeFailsClosedOnModelsAndSession` (`z-nile/go/internal/cmd/dispatch/theme_test.go:113-160`) verify extra positional args, `--cli agy` without `ANTIGRAVITY_CONVERSATION_ID`, and malformed `.models.toml`.
- **F3 [medium] — accepted (fixed in `0ca367efc1`)**: Verified dead dummy statements and unused imports are removed from `work/plan_test.go` and `plan/plan_test.go`, and all promised test cases are added and passing: `TestCollectAndCollectHotPlanParityAndIsolation` (`z-nile/go/internal/cmd/work/plan_test.go:197-320`, exercising `Collect` and `CollectHot` both without `gitx.StartSession` for the `sr == nil` fallback and with `gitx.StartSession`, plus `work.Run` exit-1 isolation for `next beta` and `next beta --optimistic` while `next alpha` and `queue` exit 0), `TestPlanGuardedRunDoesNotPublish` (`z-nile/go/internal/cmd/plan/plan_test.go:193-207`), and `TestTributaryFlowMultiThemeAndBudgetBlock` (`z-nile/go/internal/cmd/board/plan_test.go:80-121`).
- **F4 [medium] — accepted (fixed in `0ca367efc1`)**: Verified `decideOnce` (`z-nile/go/internal/cmd/work/workwalk.go:858-871`) excludes `d.Raft` from `holds` when resuming the author's own active raft (`PickTributaryUnit` guarantees `r.Holder != ""`), warns only about other held rafts, and prepends `"Resuming %s: you hold it and no live session carries it. "` when `d.Action != "done"`. Verified by `TestDecideResumeOwnActiveRaftInTributary` (`z-nile/go/internal/cmd/work/plan_test.go:151-195`).
- **F5 [low] — accepted (fixed in `0ca367efc1`)**: Verified shared `validatePlanContent` in `z-nile/go/internal/cmd/plan/plan.go:609-635` is called by both `mutatePublish` and `ValidatePlanWithSnapshot`; resolved `scope` is passed directly into `pickInTributary` in `z-nile/go/internal/cmd/dispatch/cmd.go:232,246`; `audit.RunPlans` (`z-nile/go/internal/cmd/audit/audit.go:869-875`) skips only `errors.Is(err, fs.ErrNotExist)` and reports non-`ErrNotExist` `os.ReadDir` errors (covered in `TestRunPlans`); and `z-nile/skills/zz-rules/SKILL.md:64,189` documents `plan show|check` in the main-checkout list and `plan` under `## Other commands`.

No new defects found in the round 2 changes.

## Code checks (final mode)
- **Correctness**: `z-nile/check.sh --affected` passed (195.1s, all Go packages including `plan`, `audit`, `board`, `work`, `dispatch`, `publish`, `tributaryplan`, `modtest`, `porttest`, `repoguards`, `skills --check`, `doctor --parity`, `gofmt -l`, `go vet`); `ZN_PROOF_CACHE=off ./zn check f0597` passed 6/6 criteria (41s); `./zn promote-check R0451` passed (`promote-check OK`); `./zn trace R0451 --check --file .../trace.md` passed (`ok: R0451`).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists only `A .trackers/z-nile/issues/active/f0597/acceptance/watch.txt`; neither `check.sh` nor `acceptance/plan_acceptance_test.go` was modified.
- **Weak tests**: Round 1 F3 resolved; all new tests assert on concrete return codes, stderr/stdout content, and repository state with zero dead imports or wall-clock dependencies.
- **Design adherence**: Matches `f0597.md`; F1, F2, F4, F5 gaps closed cleanly.
- **Architecture rules**: `gofmt -l` empty, `go vet` clean, fail-closed error handling restored in `plan show`, `dispatch`, and `audit.RunPlans`.
- **Performance**: Unchanged from round 1; no extra git calls introduced in hot paths.
- **Judged criteria**: None (`f0597.md:279-280`).
- **Repository safety**: All new tests run exclusively inside `gittest.NewCheckouts` / `t.TempDir()` fixtures with proper cleanup (`defer` server shutdown and listener close in `TestCollectAndCollectHotPlanParityAndIsolation`); no guard files weakened; `repoguards` green.
- **Everything in the first round**: Round 2 verified all 5 round 1 answers and introduced no new findings.
- **Lessons**: Checked `./zn lessons`; `trace.md` verified at `0ca367efc1` with every cited `file:line` confirmed against current source files.
- **Ruling line**: No `shipped:` or `Ruled (user, ...)` line added.
- **Bounded commands**: No unbounded processes or detachers added.
- **Overrides**: `Overrides: none`; zero promoted acceptance specs modified.
- **Mutants**: Unchanged (`mutants.md` covers R1–R9, 9/9 killed under `pickman_signal_jail --require`).
- **Comprehension goldfish**: Re-verified all F1–F5 commitments and `trace.md` citations against `0ca367efc1`.
- **Evidence verification**: Independently ran `z-nile/check.sh --affected`, `ZN_PROOF_CACHE=off ./zn check f0597`, `./zn promote-check R0451`, `./zn trace R0451 --check`, and verified every line reference in `trace.md`.
- **Code simplification**: Round 1 F5 deduplications (`validatePlanContent`, `pickInTributary` `scope` parameter) applied cleanly.
- **Avoid list**: No binding Avoid entry violated.
- **Taste**: No `taste.md` rule violated.
- **Designs nobody reviewed**: `f0597` passed `design-review-003.md` (`Verdict: approve`); no `Level:` raise needed.

## Judged criteria (final mode)
- none (`f0597.md` lists `### Judged: none`; `AC7` and `AC8` in `trace.md` are vacuous rows derived from the `none` lines under `### Judged` and `### Observed`).

Verdict: approve
