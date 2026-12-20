# Review 001: R0312 (final mode)
Inputs: `origin/main` (822c20cc6) ... `HEAD` `16b58d46e1` (top layer commit `e20ebd64c1`, stack `156b2d834e` `f0628` -> `8325c385c2` `f0629` -> `e20ebd64c1` `f0533` -> `16b58d46e1` trace skeleton); `R0312.md`, `R0312/check.sh`, `R0312/trace.md` (filled and verified `ok: R0312` via `./zn trace R0312 --check`), `R0312/design-review-001.md` & `design-refute-001.md`; `f0628`, `f0629`, and `f0533` documents, captures (`./zn capture`), `guesses.md`, `check.sh`, `design-review-003.md` & `design-refute-003.md`, and `results.txt`; `git diff origin/main...HEAD` (63 files); `z-nile/settings.toml` at `origin/main`; `taste.md` and `z-nile/README.md` (`## Avoid / Tried & rejected`); PRs #1513, #1514, #1515; `z-nile/check.sh --affected` (proof-cache hit `d48c99ff5596`, GATE PASSED), `./zn check R0312` (proof-cache hit `55e97708461b`), `gofmt -l`, `go vet ./...`, and `go test -count=1 ./internal/eval ./internal/cmd/eval ./internal/dream ./internal/cmd/dream ./internal/modelstep ./cmd/zn ./internal/modtest ./cmd/znlive ./internal/cmd/gostatus` (all PASS).

Checked and found clean (not raised below):
- **Trace**: `trace.md` filled for all 35 claims and 43 source files; `./zn trace R0312 --check` passes (`ok: R0312`).
- **Overrides & Mutants**: all three tickets declare `Overrides: none` and zero promoted specs under `tests/acceptance/` are modified; `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- **Avoid list & Taste**: no violation of `z-nile/README.md`'s `## Avoid / Tried & rejected` (`f0437 G40`) or `taste.md` (all Go under `z-nile/go/`, zero Luau specs/modules, no UI changes).
- **Unsettled design reviews (`f0629` & `f0533` round 3, `R0312` raft review)**: `f0629` design-review-003 F1 (`ProposerBudget` 99631) and F4, `f0533` design-review-003 F2 (round-add rule across moves/compactions) and F4 (`on` bootout check + 10 schedule tests), and `R0312` design-review-001 F1–F6 (`f0533 G27`/`G28`, `f0629 G23`, RC1–RC11) are implemented in the stack (gaps found in `f0629` F2/F3 and `f0533` F1/F3 are covered in F2, F4, F7, F8 below).
- **Repository safety (clean parts)**: `z-nile/tests/lib/cachepaths.luau` entries accurately reflect safe `fsx.ReplaceFile` writes and read-only messages; `internal/modtest/twins_test.go`'s exemption for `/internal/cmd/dream/eval.go` matches `query/rounds.go` (read-only `"approve"` verdict match, never imported by the daemon); no `syscall.Kill` outside `internal/proc`; `f0628`'s `calibrate.go`, `ablate.go`, `pairwise.go`, `measure.go`, `modes.go`, and `runner.go` (`overlayRevision` removal keys + `Runner.Keep`) match `f0628`'s design cleanly.
- **Risk posture**: all three tickets (`f0628`, `f0629`, `f0533`) are already `risk: risky` with full designs and three design-review rounds; no risk raise applies.

### F1 [high] Sequestered `R0312/check.sh` was modified during execution and the `Ruled (user, 2026-12-20)` lines in `R0312.md` have no citation in the PR
Where: `.trackers/z-nile/rafts/active/R0312/check.sh:61`; `.trackers/z-nile/rafts/active/R0312/R0312.md:130-133`; PR #1515 (`R0312/3/f0533`)
Evidence: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` outputs:
`M	.trackers/z-nile/rafts/active/R0312/check.sh`
(line 61 adds the `"grok-cli"` probe line to RC2 inside squashed layer commit `e20ebd64c1`). Under `zz-review` Code mode Check 2 (Sequestration), any non-`R100` change to a sequestered `check.sh` is **high**. In addition, `R0312.md:130-133` adds `Ruled (user, 2026-12-20): "1: q1a"` and `Ruled (user, 2026-12-20): "1: q2a"`, while PR #1515's comment (`IC_kwDOUxfRZM8AAAAB1ep3iw`) does not name where the owner said those words (`zz-review` Check 11a) and squashing `03d6586002` into `e20ebd64c1` removed the standalone owner commit from the branch history.
Critique: Even though dispatch state (`answered-1.md`) and unreachable commit `03d6586002` indicate the owner authorized Q1/Q2 after `f0529` landed `"grok-cli"` in `modelstep.ToolInputRuntimes`, leaving an uncited modification to a sequestered `check.sh` and uncited `Ruled (user, ...)` quotes in the PR breaks the sequestration and ruling-quotation guards. The tempting fix is to revert `R0312/check.sh` (which turns RC2 red against `origin/main`) or ignore the check.
Consequences: Reverting `R0312/check.sh` without updating `origin/main` first breaks `R0312/check.sh` RC2; keeping the edit on the branch without an explicit PR citation and owner waiver leaves Check 2 and Check 11a red.
Recommendation: escalate to the user: do not edit `R0312/check.sh` again during execution. In PR #1515, explicitly cite where the owner issued rulings `"1: q1a"` and `"1: q2a"` (dispatch `answered-1.md` and owner commit `03d6586002`), and ask the owner either to waive the 1-line `M .trackers/z-nile/rafts/active/R0312/check.sh` change via `## Open to the human` or to land the pre-ready RC2 update on `origin/main` so `git diff origin/main...HEAD` has zero modifications to sequestered `check.sh` files.
Erred: zz-execute
Upstream: z-ready

### F2 [high] `internal/cmd/dream/dream.go` (`audit`) leaks caller credentials/markers, hardcodes `claude`, drops `PreflightCLI` and `MaxCalls`/`MaxMinutes`, halves the timeout, and breaks checkout containment on Linux
Where: `z-nile/go/internal/cmd/dream/dream.go:25`, `:562-564`, `:585-596`, `:637-657`; `z-nile/go/internal/cmd/dream/schedule_test.go:255-359`
Evidence: Five concrete defects in `r.audit` against `f0533.md:118-127`:
1. **Unscrubbed environment leaked to model step** (`dream.go:648`): passes `Env: r.environ` verbatim to `modelstep.Drive`, exposing `CLAUDECODE`, `ZN_DISPATCH`, `GH_TOKEN`, `GITHUB_TOKEN`, `SSH_AUTH_SOCK`, and `GIT_*` to a model running with `bypassPermissions`, contradicting `f0533.md:125` ("the environment the caller's less the agent and dispatch markers f0529's G9 strips").
2. **Hardcoded `claude` gate before `.models.toml`** (`dream.go:562-564`): `if cliName != "claude"` skips `agy`, `cursor`, and `grok` unconditionally before reading `.models.toml` or checking `modelstep.ToolInputRuntimes`, contradicting `f0533.md:120-122` (validate `.models.toml` via `WalkAt`, pick CLI via `CLIFor`, resolve alias, then check `slices.Contains(modelstep.ToolInputRuntimes, spec.Runtime)`). A malformed `.models.toml` with `--cli agy` therefore prints the wrong skip reason, and valid runtimes in `ToolInputRuntimes` can never run.
3. **Missing `PreflightCLI`, missing `MaxCalls`/`MaxMinutes`, and wrong deadline**: `guardutil.PreflightCLI` / `FormatRefusal` (`f0533.md:124`) are never called; `modelstep.ModelSpec` (`dream.go:638-644`) omits `MaxCalls: spec.MaxCalls` and `MaxMinutes: spec.MaxMinutes` (`f0533.md:121`); and `auditTimeout` is `10 * time.Minute` (`dream.go:25`) instead of `20 * time.Minute` (`AuditMinutes = 20`, `f0533.md:121`).
4. **Physical vs. logical path bug in work-folder check**: `dream.go:585,592` compares symlink-resolved `phys` against unresolved `r.root` and checks only `r.root` rather than all checkouts from `git worktree list` (`f0533.md:123`). In `schedule_test.go:349`, `TestAuditDeadline` puts `home = filepath.Join(repo, ".cache", "home")` with `checking == false` and passes on macOS only because `repo` (`/var/folders/...`) is unresolved while `phys` (`/private/var/folders/...`) is resolved so `filepath.Rel` begins with `".."`; on Linux (where `/tmp` is not a symlink), `TestAuditDeadline` fails with `the work folder ... lies in the checkout`, and on macOS a symlinked checkout path silently bypasses the outside-checkout guard.
5. **No sweep of stale `run-*` folders** older than 1 day (`f0533.md:123`).
Critique: Leaking credentials and agent markers into an auto-approved model step is a security/authority hole; hardcoding `claude` breaks multi-runtime support and step ordering; and comparing physical against logical paths breaks both the confinement guard and Linux test portability. The tempting fix is to just change `10` to `20` and swap `cliName != "claude"` for `ToolInputRuntimes`.
Consequences: Fixing `dream.go:592` to resolve `r.root` and all worktrees physically will make `TestAuditDeadline` fail until its `home` is moved outside `repo` (a separate `t.TempDir()`). Fixing `Env` scrubbing must preserve `PATH`, `HOME`, `TMPDIR`, and `ZN_LIVE=off` while stripping credentials (`GH_TOKEN`, `GITHUB_TOKEN`, `GH_ENTERPRISE_TOKEN`, `GITHUB_ENTERPRISE_TOKEN`, `SSH_AUTH_SOCK`), `GIT_*`, `boundcmd.AgentMarkers`, `boundcmd.AgentOwn`, and `ZN_DISPATCH`. Fixing step ordering also means `r.audit` validates `.models.toml` via `WalkAt` before checking `ToolInputRuntimes` and runs `guardutil.PreflightCLI` before `driveFn`.
Recommendation: In `z-nile/go/internal/cmd/dream/dream.go`: (1) build a scrubbed child env for `modelstep.Drive` matching `f0529` G9 (strip credentials, `GIT_*`, agent/dispatch markers, set `ZN_LIVE=off`); (2) execute `f0533.md:118-127` steps 0–7 in order (`WalkAt` -> `CLIFor` -> `ResolveActivityAlias` -> `slices.Contains(modelstep.ToolInputRuntimes, spec.Runtime)` -> `PreflightCLI`/`FormatRefusal`); (3) set `auditTimeout = 20 * time.Minute` and forward `MaxCalls: spec.MaxCalls, MaxMinutes: spec.MaxMinutes`; (4) compare `phys` against the physical paths of `r.root` and every worktree from `git worktree list --porcelain` and sweep `run-*`/`state-*` entries older than 24h in `work`; (5) update `TestAuditDeadline` to put `home` outside `repo` and add unit tests asserting `auditTimeout == 20*time.Minute`, scrubbed env (no `GH_TOKEN`/`CLAUDECODE`/`ZN_DISPATCH`), `MaxCalls`/`MaxMinutes` forwarding, `ToolInputRuntimes` acceptance for `agy`/`cursor` and refusal for `kimi`, and refusal when `work` lies inside a checkout or linked worktree (both logical and physical paths).
Erred: zz-execute
Upstream: none

### F3 [high] `ProposerContaminated` allows symlink escapes inside the workspace and unexpanded `~`/`$HOME` paths
Where: `z-nile/go/internal/eval/optimize.go:542-566`; `z-nile/go/internal/eval/optimize_test.go:266-291`
Evidence: `ProposerContaminated` checks:
```go
cand := fp
if !filepath.IsAbs(cand) {
    cand = filepath.Join(wsLogical, cand)
}
cand = filepath.Clean(cand)
candPhys := resolveLongestExisting(cand)
if !isInsideDir(cand, wsLogical) && !isInsideDir(cand, wsPhys) && !isInsideDir(candPhys, wsPhys) {
    return fp
}
```
Two concrete bypasses:
1. If a symlink `ws/link.md` (or a replaced `ws/SKILL.md`) points to `/etc/passwd` or `../../repo.git/config`, calling `Read{"file_path": "link.md"}` gives `isInsideDir(cand, wsLogical) == true` and `isInsideDir(candPhys, wsPhys) == false`. Because line 561 uses `&&`, `!true && ...` is `false` and `ProposerContaminated` returns `""` (clean).
2. Calling `Read{"file_path": "~/secret"}` or `Read{"file_path": "$HOME/.ssh/id_rsa"}` has `filepath.IsAbs(fp) == false`, so `filepath.Join(wsLogical, fp)` places `cand` and `candPhys` inside `wsLogical`/`wsPhys`, returning `""` (clean) in violation of `f0629` AC3 (`a proposer tool call outside its workspace (... $HOME)`).
Critique: `ProposerContaminated` is the contamination guard against prompt-injected exfiltration from `results.md` (`f0629` O12). Using `&&` lets lexical containment override a physical symlink escape, and joining `~`/`$` paths onto `wsLogical` misses tilde/variable expansion. The tempting fix is to check only `!isInsideDir(candPhys, wsPhys)`.
Consequences: Requiring BOTH `(isInsideDir(cand, wsLogical) || isInsideDir(cand, wsPhys)) && isInsideDir(candPhys, wsPhys)` keeps logical (`/var/...`) and physical (`/private/var/...`) workspace spellings valid for real files inside the workspace while catching every symlink escape; rejecting `strings.HasPrefix(fp, "~")` and `strings.Contains(fp, "$")` before joining blocks unexpanded home/env paths while keeping `SKILL.md` and `results.md` valid.
Recommendation: In `z-nile/go/internal/eval/optimize.go:542-566`: (1) reject `strings.HasPrefix(fp, "~")` or `strings.Contains(fp, "$")` (returning `fp`); (2) replace line 561 with `if (!isInsideDir(cand, wsLogical) && !isInsideDir(cand, wsPhys)) || !isInsideDir(candPhys, wsPhys) { return fp }`. Add cases to `TestRuleO12_ProposerContaminated` for a workspace symlink pointing outside `ws`, `~/secret`, `$HOME/secret`, and valid logical/physical paths inside `ws`.
Erred: zz-execute
Upstream: z-design

### F4 [high] `internal/cmd/dream/eval.go` reads `guesses.md` at `prep` using `rework.md`'s path at `r.rev`, leaving `Must catch:` blank for active or done reworked issues
Where: `z-nile/go/internal/cmd/dream/eval.go:322`
Evidence: In `evalCases` (guess ruling change branch), `p` is the path of `rework.md` at `r.rev` (e.g. `.trackers/z-nile/issues/active/f0120/rework.md` for a code-stage rework or `.trackers/z-nile/issues/done/f0120/rework.md` for a reworked issue that later landed). Line 322 runs:
```go
gs, _ := r.git("show", prep+":"+filepath.Dir(p)+"/guesses.md")
```
At the `tracker: prep <id> ...` commit `prep`, the issue lived in backlog (`issues/<id>/guesses.md`), not `active/<id>/` or `done/<id>/`. `git show` therefore fails silently, `gs` and `q` are `""`, and the generated `gold.md` prints `Must catch: G<n>:  (the owner: ...)` with no guess question. In addition, `eval.go:32` parses `guesses.md` with a private `guessQRe` regex instead of the single reader `query.ParseGuesses` (`f0533.md:61`, `zz-arch` rule 5).
Critique: Any reworked ticket that is active or landed produces a malformed eval case missing the guess question. The acceptance test missed it only because its fixture ticket stayed in backlog. The tempting fix is to strip `active/` and `done/` from `filepath.Dir(p)`.
Consequences: Stripping lifecycle segments still breaks if the tracker root moved between `prep` and `r.rev` (e.g. `z-nile/.tracker` -> `.trackers/z-nile`). Searching `prep`'s tree for `/<id>/guesses.md` (just as `r.docAt` at `eval.go:53` already searches for `/<id>/<id>.md`) handles every move and root rename cleanly.
Recommendation: In `z-nile/go/internal/cmd/dream/eval.go`, locate `<any>/<id>/guesses.md` in `prep`'s tree (generalizing `r.docAt` into a `fileAt(rev, suffix)` helper) and parse it with `query.ParseGuesses` (`f0533.md:61`). Add a test where `rework.md` lives under `done/<id>/` (or `active/<id>/`) at `r.rev` while `prep` wrote `issues/<id>/guesses.md`, asserting `gold.md`'s `Must catch:` includes the guess question from `prep`.
Lesson: zz-rules/item-history-spans-moves-and-compaction
Erred: zz-execute
Upstream: z-design

### F5 [high] `internal/cmd/dream/schedule.go` (`realRunner`) runs `launchctl`/`crontab` without a deadline (`proc.RunBounded` 30 s)
Where: `z-nile/go/internal/cmd/dream/schedule.go:257-266`
Evidence: `realRunner` executes `exec.CommandContext(ctx, phys, args...).Run()` directly with no timeout, while `cmd/zn/main.go` passes `context.Background()`. `f0533.md:130` explicitly requires running the resolved tool through `proc.RunBounded` (30 s), and `zz-arch` rule 2 forbids any wait without a deadline (`zz-review` Check 11: Bounded commands).
Critique: A hung `launchctl` or `crontab` blocks `zn dream schedule` forever and leaks its process group. The tempting fix is `context.WithTimeout(ctx, 30*time.Second)` alone on `exec.CommandContext`, which does not tear down child process groups cleanly.
Consequences: Routing through `z-nile/go/internal/proc` (`proc.RunBounded` with a 30-second limit) bounds wall time and kills the child's process group cleanly while staying compliant with `cmd/sigguard`.
Recommendation: Update `realRunner` in `z-nile/go/internal/cmd/dream/schedule.go` to execute `phys` via `proc.RunBounded` with a 30-second deadline (passing `stdin` and capturing stdout/stderr/exit code), and add an in-package test with a sleeping fake script verifying that the timeout triggers and terminates the child promptly.
Erred: zz-execute
Upstream: none

### F6 [high] `f0533` E6's explicit Tier 3 stop rule (and `f0628` E5 / `f0629` E4 Phase 1 live-CLI experiments) were skipped without owner escalation
Where: `.trackers/z-nile/issues/active/f0533/f0533.md:210`, `:279`; `.trackers/z-nile/issues/active/f0629/f0629.md:395`, `:455`; `.trackers/z-nile/issues/active/f0628/f0628.md:387`, `:450`
Evidence: `f0533.md:210` (E6, `Guess (prep) G24`) states:
> A real run was refused in prep by the session's permission check (an unattended `claude -p` with full permissions), so it runs in Phase 1, once, after the build: `./zn run --time 1500 -- ./zn dream --since 1d --cli claude` in the build worktree; record `Seed:`, the tokens, the minutes, the number of pairs parsed and dropped, and the scan's result. ... Stop rule: still missed after two revisions, the scan still discarding a run that read only `docs/`, or the executor's session refusing the call is a Tier 3 stop that reports what was tried; the raft never lands with `Seed: missed`.
In `f0533.md:279`, the executor recorded `E6 real CLI ./zn dream --since 7d --cli claude skipped under headless dispatch (ZN_DISPATCH=1, no live CLI call)` without escalating it as a question (it only added a note under "Execution notes (no decision needed)" in `answered-1.md`). `f0628` E5 (real ablation/pairwise run) and `f0629` E4 (real `claude` `FilesOnly` proposer call testing outside `Write`/`Edit` refusal through built `Drive`) were likewise skipped without owner authorization.
Critique: Neither prep nor build has ever run `f0533`'s `AuditPrompt` + `ScanCall` against a real `claude` CLI on the real docs, and `f0533` explicitly designated skipping/refusing E6 as a Tier 3 stop so the raft cannot land with an unproven doc audit or `Seed: missed`. The tempting fix is to waive E6/E4/E5 in the refute file.
Consequences: Waiving a Tier 3 stop rule is the owner's decision, not an agent's (`zz-review`: Never prescribe a cut). Either the probes run in an interactive session and their results are recorded, or the owner explicitly waives them.
Recommendation: escalate to the user: either run `f0533` E6 (`./zn run --time 1500 -- ./zn dream --since 1d --cli claude`), `f0629` E4, and `f0628` E5 in an interactive session with live CLI access and record the observed outputs in each issue's Verification log, or obtain an explicit owner ruling (in `## Open to the human` / `questions.md`) waiving E6's Tier 3 stop rule (and E4/E5) in favor of post-landing observation (`OC2`).
Erred: zz-execute
Upstream: none

### F7 [medium] Multiple `TestRuleO<n>_` and `TestRuleC<n>_` package tests are constant/help stubs that never test their rule, and `TestRuleO1_OptimizeFlagsOutsideOptimize` covers only 8 of 16 mode×flag cases
Where: `z-nile/go/internal/cmd/eval/optimize_test.go:66-164`; `z-nile/go/internal/eval/optimize_test.go:116-201`, `:293-328`; `z-nile/go/internal/cmd/eval/modes_test.go:190-237`, `:297-302`
Evidence:
- In `cmd/eval/optimize_test.go`: `TestRuleO15_HelpDocumentsDryRunAndOptimize` checks only `--help` (never runs `--dry-run`); `TestRuleO16_ExitCodes`, `TestRuleO17_InterruptExitCode`, and `TestRuleO23_OfferFailureConstant` check only integer constant values (`exitOK != 0`, `exitInterrupt != 130`, `c == 6`); `TestRuleO20_FormatPercentBP` tests only `formatPercentBP`; `TestRuleO22_CalibrationHelpMention` checks only that `--help` contains `"calibrate"`.
- `TestRuleO1_OptimizeFlagsOutsideOptimize` (`cmd/eval/optimize_test.go:66-87`, R0312 RC11) tests only 8 combinations (omitting `--proposer` and `--proposer-cli` on `calibrate`, `--max-cost`/`--max-iters`/`--proposer-cli` on `--ablate`, and `--max-cost`/`--max-iters`/`--proposer` on `--ab`) instead of all 4 flags across all 4 modes (16 cases, `R0312.md:64`).
- In `internal/eval/optimize_test.go`: `(*Runner).Optimize` is never called anywhere in the file, despite `f0629.md:441` step 4 requiring fake-`Drive` package tests for O5–O10, O12, O13, O17–O19, and O23 (including log-write failure through `OptimizeRequest.Log`). `TestRuleO6_ScratchRepoAndPlumbingCommit` never checks `--template` on `initScratchRepo` or that `repo.git/hooks` is empty (`f0629.md:226`, `design-refute-003` F2). `TestRuleO7_LoopStopRules`, `TestRuleO9_HoldoutEstimateZeroWhenEmpty`, `TestRuleO13_CompareSuiteSnapshot`, `TestRuleO18_OptimizeFolderNamePattern`, and `TestRuleO19_SkillFolderOf` test only isolated helper snippets or constants.
- In `cmd/eval/modes_test.go`: `TestRuleC2_CalibrateDrawAndSecondPass` runs only `--dry-run` (never exercises the second pass), and `TestRuleC18_ExitCodes` checks only constant values.
Critique: `z-nile/check.sh --affected` runs package `go test` and not sequestered `acceptance/` files. Replacing behavioral `TestRuleO<n>_`/`TestRuleC<n>_` package tests with constant checks passes `go test -list` while giving zero regression coverage in `go test` for `Optimize`, interrupt handling, log failure, `verifyScratchRepo`, or dry-run refusals. The tempting fix is to add a single token assertion to each stub.
Consequences: Fast in-process fake-`Drive` package tests catch regressions in milliseconds during `z-nile/check.sh --affected` and genuinely enforce `f0629` O6/O1–O24 and R0312 RC11.
Recommendation: Replace the stub tests with real behavioral tests: (1) in `internal/eval/optimize_test.go`, add fake-`Drive` `(*Runner).Optimize` tests covering O7 (3-streak and cost-cap stops), O9 (holdout once after last proposer, overfit exit 1, errored holdout exit 4, `Keep == nil`), O13 (`verifyScratchRepo` detecting planted hooks, modified config, moved HEAD, extra ref -> exit 5), O17 (cancelled ctx -> exit 130 and optimize folder removed), O18 (optimize folder survives `sweepWorkRoot`), O23 (failing `OptimizeRequest.Log` -> exit 6), and O6 (`repo.git/hooks` empty and `core.hooksPath=/dev/null` on `runIdx`); (2) in `cmd/eval/optimize_test.go`, expand `TestRuleO1_OptimizeFlagsOutsideOptimize` to all 16 mode×flag cases and test real `--dry-run` (`TestRuleO15`), real `FilesOnly` refusal (`TestRuleO20`), and real calibration line emission (`TestRuleO22`); (3) in `cmd/eval/modes_test.go`, exercise the second-pass fill logic in `TestRuleC2`.
Lesson: zz-test/a-test-must-fail-with-the-feature-deleted
Erred: zz-execute
Upstream: none

### F8 [medium] `internal/cmd/eval/optimize.go` creates `optimize.lock` and `optimize-<date>.md` before `resolveWorkRoot`/`PreflightCLI`, and spawns one `git cat-file` process per file in `checkCleanAgainstHead`
Where: `z-nile/go/internal/cmd/eval/optimize.go:163`, `:329-364`
Evidence:
1. `runOptimize` calls `eval.OpenOptimizeFiles` at line 329 (creating `.cache/evals/<target>/`, `optimize.lock`, and `optimize-<date>.md`) before calling `resolveWorkRoot` (line 339) and `PreflightCLI` (line 356). If either refuses with exit 3, the lock and an empty log file are left behind, contradicting `f0629` AC2 / O2 ("Optimize exits 3 before any CLI starts, writing nothing and leaving no work folder").
2. `checkCleanAgainstHead` (`optimize.go:163`) calls `gitRawOutput(ctx, root, environ, "cat-file", "blob", start+":"+p)` inside the loop over every file in `z-nile/evals/<target>` and `g.Instructions` (spawning ~175 sequential `git cat-file` processes for a skill with 128 lessons + suite files), violating `zz-arch`'s `Reading git (f0643)` rule ("a command that reads several objects or refs of one repository reads them through a Reader, not one process per read").
Critique: Leaving created files on exit-3 refusals breaks the "writes nothing" contract, and per-file `git cat-file` spawns scale poorly as skill lessons grow. The tempting fix is to simply move `OpenOptimizeFiles` below `PreflightCLI`, which would let preflight run before detecting a symlinked `optimize.lock` or `optimize-<date>.md`.
Consequences: Calling read-only `eval.CheckOptimizeDirs` before `resolveWorkRoot` and `PreflightCLI`, then calling `eval.OpenOptimizeFiles` only after both pass, preserves "symlink refuses before any CLI" AND "writes nothing on every exit-3 refusal". Reading blobs through `gitx.SessionReader` (or `guardutil.BatchBlobs`) eliminates O(N) process spawns while preserving exact raw byte comparisons.
Recommendation: In `z-nile/go/internal/cmd/eval/optimize.go`: (1) call `eval.CheckOptimizeDirs` before `resolveWorkRoot` and `PreflightCLI`, and move `eval.OpenOptimizeFiles` after `PreflightCLI`; (2) replace the per-file `gitRawOutput(..., "cat-file", "blob", ...)` loop in `checkCleanAgainstHead` with `gitx.SessionReader` (or `guardutil.BatchBlobs`). Add a package test verifying neither `optimize.lock` nor `optimize-<date>.md` is created when `resolveWorkRoot` refuses.
Erred: zz-execute
Upstream: none

### F9 [medium] `internal/cmd/dream/dream.go` omits the stdout summary counts / `Seed: missed`, omits report-section `not read:` lines, and runs `git check-ignore` per path
Where: `z-nile/go/internal/cmd/dream/dream.go:142`, `:315`, `:367-412`, `:480-487`, `:531-534`
Evidence:
1. Line 142 prints `dream: wrote .cache/dream/<date>.md\n`, dropping the summary counts and `Seed: missed` required by `f0533.md:129` (`dream: wrote .cache/dream/<date>.md (<n> lesson, <n> taste, <n> dead, <n> pairs, <n> eval[, Seed: missed])`) and `f0533.md:107`.
2. Lines 315 and 480–487 append `harvest.md` and `rework.md` parse errors only to `r.notRead` (stderr) and never print `<section> not read: <why>` inside the report under `## Lesson candidates` / `## Taste candidates` as `f0533.md:107, 172` require (`Taste candidates not read: <file>: <error>`).
3. Lines 531–534 spawn one `git check-ignore -q --no-index <rel>` process per missing path in `deadRefs` instead of one `git check-ignore --no-index --stdin` call (`f0533.md:117`).
Critique: A scheduled nightly run logs stdout/stderr to `.cache/dream/schedule.log`, and anyone opening `.cache/dream/<date>.md` directly never sees `not read:` parse failures that were only printed to stderr.
Consequences: Appending the counts and optional `, Seed: missed` to stdout keeps the `dream: wrote .cache/dream/<date>.md` prefix intact for existing tests; printing `<section> not read:` inside the report only when errors occur keeps clean reports byte-identical.
Recommendation: In `z-nile/go/internal/cmd/dream/dream.go`: (1) include the five counts and optional `, Seed: missed` in the stdout line (`f0533.md:129`); (2) emit `<section> not read: <why>` lines under `## Lesson candidates` and `## Taste candidates` when `ParseHarvest`/`rulings.Parse`/`ParseRework` fail (`f0533.md:107, 172`), with unit tests for malformed files; (3) batch `git check-ignore --no-index --stdin` in `deadRefs`.
Erred: zz-execute
Upstream: none

### F10 [low] `modelstep.ToolCalls` iterates `cursor-cli`'s `tool_call` map in non-deterministic order
Where: `z-nile/go/internal/modelstep/final.go:195-219`
Evidence: `ToolCalls` iterates `for k, v := range tc` directly over `map[string]any`, whereas `collectCursorToolCall` at `final.go:297-302` sorts `keys` with `slices.Sort(keys)`. If a `tool_call` object carries multiple sub-object keys, `name` and overlapping input keys vary non-deterministically between runs.
Critique: Minor determinism inconsistency between `ToolCalls` and `ToolInputs`.
Consequences: none.
Recommendation: Sort `tc`'s keys with `slices.Sort` before iterating in `ToolCalls` (`z-nile/go/internal/modelstep/final.go:195`), matching `collectCursorToolCall`.
Erred: zz-execute
Upstream: none

## Judged criteria (final mode)
- none (`f0628`, `f0629`, and `f0533` each specify `Judged: none`).

Verdict: changes
