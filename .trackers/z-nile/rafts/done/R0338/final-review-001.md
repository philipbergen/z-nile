# Review 001: R0338 (final mode)

Inputs: `.trackers/z-nile/rafts/active/R0338/{R0338.md,check.sh,trace.md}`, `.trackers/z-nile/issues/active/f0619/{f0619.md,check.sh,guesses.md,mutants.md,results.txt,harvest.md,design-review-003.md,design-refute-003.md,acceptance/*}`, `.trackers/z-nile/issues/active/d0668/{d0668.md,check.sh,results.txt}`, `./zn capture f0619`, `git diff origin/main...HEAD` (`74a730255...1d29404644`, 39 source/test files plus skills and tracker files), `z-nile/skills/{zz-review,zz-rules,zz-test,zz-arch,zz-execute}/SKILL.md`, `z-nile/tests/acceptance/{c0117/docs.spec.luau,c0488/done-cas-skip.spec.luau,c0614/guards-and-docs.spec.luau}`, `origin/main:z-nile/settings.toml`.

### F1 [high] `ZN_PROOF_CACHE=off ./zn check f0619` fails `AC1`–`AC6` under `agy` and `agent` dispatch steps because `gittest.Env` drops `ZN_DISPATCH` while keeping `ZN_CLI`

Where: `z-nile/go/internal/gittest/gittest.go:28-39`, `z-nile/go/internal/gittest/gittest_test.go:56-66`, `z-nile/go/internal/cmd/finish/finish.go:70`, `z-nile/go/internal/cmd/model/modelguard.go:189-197`, `.trackers/z-nile/issues/active/f0619/acceptance/fixture_test.go:182-186,311`.

Evidence: Running `ZN_PROOF_CACHE=off ./zn check f0619` in this dispatched `agy` review session (`ZN_DISPATCH=1`, `ZN_CLI=agy`) exited `1` (`3/9 criteria passed`), failing `AC1` through `AC6`. Running `TestAC1TrainAndDirectLandTheSameShape` directly in a scratch module copy (`./zn run --time 120 -- ... go test -v -run ^TestAC1TrainAndDirectLandTheSameShape$ ./internal/f0619accept`) printed:
`finish c0001: code=1 — finish: the model guard cannot judge this agy session: no .models.toml on the walk: nothing defaults (add one at the repository root)`.
Clearing `ZN_CLI=` made `AC1`–`AC9` pass (`9/9`).

Critique: `f0619/check.sh` runs `go test` directly under `ac.sh`, outside `testpool.strippedSpecVars` (`z-nile/go/internal/testpool/types.go:308-333`) and `tests/run`'s `fence.STEP_VARS` / `fence.CLI_VARS` (`z-nile/tests/lib/fence.luau:91-123`). `gittest.isolated` (`gittest.go:28-39`) documents that it drops `"those of a dispatched step, which no fixture may have"`, and `design-review-003.md:20` relied on `gittest.Env(t)` to isolate `f0619`'s fixture. However, `gittest.isolated` strips `ZN_DISPATCH` and `ZN_DISPATCH_DIR` while leaving `ZN_CLI`, `ZN_DISPATCH_CLI`, `ZN_HEADLESS`, `ZN_DISPATCH_HOME`, `ZN_DISPATCHER_PID`, `ZN_VIA`, and CLI session variables (`ANTIGRAVITY_APP_DATA_DIR`, `ANTIGRAVITY_AGENT`, `ZN_ACCOUNT`). With `ZN_DISPATCH` stripped and `ZN_CLI=agy` (or `agent`) inherited, `model.Guard` (`modelguard.go:191-197`) treats `finish.Run` inside `newFixture` as an interactive `agy`/`agent` session (`watched == true`) and fails because the fixture has no `.models.toml`. On `claude`, `watched` is `false`, and `./zn finish` cached an `item-check` receipt whose key does not include `ZN_CLI`, hiding the failure until `ZN_PROOF_CACHE=off`.

Consequences: `ZN_PROOF_CACHE=off ./zn check f0619` (and any cold-cache `./zn check f0619`, `./zn check R0338`, or `go test` using `gittest.Env(t)` that calls `finish.Run` / `commit.Run` / `status.Run`) fails 6 of 9 acceptance criteria whenever run from an `agy` or `agent` step or shell.

Recommendation: Do not edit sequestered `.trackers/z-nile/issues/active/f0619/acceptance/fixture_test.go`. Because `f0619/check.sh:17` copies `$ZN_ROOT/z-nile/go` into `$WORK/go`, add the missing step and CLI variables (`ZN_CLI`, `ZN_DISPATCH_CLI`, `ZN_HEADLESS`, `ZN_DISPATCH_HOME`, `ZN_DISPATCHER_PID`, `ZN_VIA`, `CLAUDE_CODE_SESSION_ID`, `KIMI_SESSION_ID`, `GROK_SESSION_ID`, `ZN_ACCOUNT`, `ANTIGRAVITY_CONVERSATION_ID`, `ANTIGRAVITY_APP_DATA_DIR`, `ANTIGRAVITY_AGENT`) to `isolated` in `z-nile/go/internal/gittest/gittest.go:32-39` (keeping `ZN_ACTOR` inherited as pinned by `TestEnvExtraReplacesTheInheritedValue` at `gittest_test.go:33`), extend `TestEnvDropsTheStep` in `z-nile/go/internal/gittest/gittest_test.go:56-66` to assert they are dropped, and verify `ZN_CLI=agy ZN_PROOF_CACHE=off ./zn check f0619` passes `9/9`.

Erred: zz-test
Upstream: z-design

### F2 [high] `dispatcher.done` runs `./zn done` via `proc.RunBounded`, whose `ZN_BOUNDED_DEADLINE` causes `znlive train-enqueue` to refuse the default `.cache/live` state directory and bypass the merge train on every `auto_merge = [..., "run"]` landing

Where: `z-nile/go/internal/cmd/dispatch/land.go:89-91,132-136`, `z-nile/go/internal/proc/bounded.go:117-118`, `z-nile/go/internal/livecmd/client.go:57-66,125`, `z-nile/go/internal/cmd/stateutil/liveemitter.go:318-324`.

Evidence: Running an end-to-end probe of `dispatchcmd.Run` with `auto_merge = ["prep", "raft", "run"]`, a built `<main>/.cache/bin/znlive`, and default live state (`ZN_LIVE=`, `ZN_LIVE_DIR=`, `PICKMAN_FENCE_SPECS=`, `ZN_BOUNDED_DEADLINE=`) printed:
`train: znlive train-enqueue: cannot find the state directory (refusing the repository's own state directory .../main/.cache/live: ZN_BOUNDED_DEADLINE is set, so this is a check or a probe. Name a throwaway directory with ZN_LIVE_DIR (or ZN_LIVE_ALLOW_DEFAULT=1 to mean it)). Run it inside the repository, or pass --dir; landing directly`
and `<main>/.cache/live` was never created or contacted.

Critique: `f0619.md:257` and `land.go:89-90` specify that `landRun` runs `./zn done <R-id> --match-head <head>` with `ZN_DISPATCH` cleared `"so the landing joins the merge train"`. However, `dispatcher.done` (`land.go:135`) invokes `./zn done` via `proc.RunBounded`, which unconditionally injects `ZN_BOUNDED_DEADLINE=<epoch>` into the child environment (`proc/bounded.go:118`). In a real repository (where `ZN_LIVE_DIR` is unset, so `where.StateDir` resolves to `<main>/.cache/live`), both `livecmd.resolveDirFromForOp` (`livecmd/client.go:57-66`, for `train-enqueue` and `train-report`) and `stateutil.ResolveInProcessLiveDir` (`liveemitter.go:318-324`, for `afterLanding`'s `landed` and `release` events) reject the default directory with exit `3` whenever `ZN_BOUNDED_DEADLINE` is set and `ZN_LIVE_ALLOW_DEFAULT != "1"`. `TestAC6DispatcherLandsTheRunThroughDone` missed this because `newFixture` sets `ZN_LIVE=off` and `ZN_LIVE_BIN=`, exercising only the direct fallback in `dispatchRun`.

Consequences: Every unattended `./zn dispatch` run with `auto_merge = ["prep", "raft", "run"]` fails to join the merge train (`trainUnavailable`, exit `3`), falls back to racing on the direct push path (defeating `f0619` P1, S1, and S3 for dispatched runs), and silently drops its post-landing live events.

Recommendation: Add an opt-out option on `proc.RunOptions` (for example `OmitDeadlineEnv bool`, defaulting to `false` so `./zn run` and existing `proc_test.go` cases still export `ZN_BOUNDED_DEADLINE`) and set it in `dispatcher.done` (`z-nile/go/internal/cmd/dispatch/land.go:135`, and `dispatcher.runZn` at `gate.go:566` if appropriate) whenever `d.env.Environ` does not already carry `ZN_BOUNDED_DEADLINE` (so an outer `./zn run` probe still propagates its fence marker, without leaking `ZN_LIVE_ALLOW_DEFAULT=1` into `check.sh` subprocesses). Add an integration test in `z-nile/go/internal/cmd/dispatch/run_test.go` verifying that `landRun` against a repository with `<main>/.cache/bin/znlive` and no `ZN_LIVE_DIR` actually lands through `<main>/.cache/live`'s merge train (`train-status` history shows `state: "landed"`).

Erred: zz-execute
Upstream: z-design

### F3 [medium] `q.enqueue` swallows `RemoteMain` errors when `q.originMain == ""`, stranding queued `zn done` callers in `StateQueued` for the full 2-hour `SlotLifetime` instead of falling back to `--direct`

Where: `z-nile/go/internal/mergetrain/state.go:103-112,185-188`, `z-nile/go/internal/mergetrain/train.go:125-134,260-290`, `z-nile/go/internal/livecmd/train.go:13-33`, `z-nile/go/internal/where/where.go:260-292`.

Evidence: Running a `mergetrain.New` probe where `Ops.RemoteMain` returns `("", errors.New("fatal: Could not read from remote repository"))` (`SlotLifetime: 150ms`, `TickEvery: 15ms`) succeeded on `Enqueue` (`err == nil`), emitted `{Slot:s1 Action:queued Position:1}`, left `OriginMain=""` and `Base=""`, emitted no `verify`, `rebuild`, or `push` line, and blocked until `SlotLifetime` expired with `{Slot:s1 Gen:1 End:timeout Why:the slot is older than 150ms}`.

Critique: In `Train.Enqueue` (`mergetrain/train.go:125`), `t.remote("")` runs `git ls-remote -- origin refs/heads/main`. In `q.enqueue` (`mergetrain/state.go:103-105`), `if remote.Err == nil { q.observe(remote.Main, remote.Held) }` discards `remote.Err` (violating `zz-arch` Rule 2: errors returned and never swallowed). When `q.originMain` is still `""` — which happens on a transient network error at first enqueue, or permanently on any SSH-cloned repository whose `SSH_AUTH_SOCK` / `GIT_SSH_COMMAND` was stripped from the autostarted `znlive` daemon by `where.DaemonEnv` (`where.go:260-292`) — `q.settle` (`state.go:186-188`) hits `if q.originMain == "" { continue }`, assigning no `Base` to slot 0 or any slot behind it. Because `timers()` (`train.go:274-287`) only polls `t.remote` when `StateLanding` is due, nothing ever retries `RemoteMain` for `StateQueued` slots.

Consequences: Whenever `znlive` cannot `git ls-remote` `origin` on startup (for example SSH agent auth stripped by `DaemonEnv`, or a brief network/GitHub outage), `zn done` prints `train: queued (position 1)`, hangs for `DefaultSlotLifetime` (2 hours), and then exits `1` (`trainFailed`) instead of immediately receiving exit `3` (`unavailable`) and landing via the caller's own shell credentials on the direct path (`D5.2`).

Recommendation: When `q.originMain == ""` and `(remote.Err != nil || remote.Main == "")`, have `q.enqueue` refuse before queueing with a sentinel error (such as `ErrUnavailable`, mapped to `"unavailable"` -> `ExitUnavailable` = `3` in `z-nile/go/internal/livecmd/train.go:14-16`), so `landOnTrain` (`z-nile/go/internal/cmd/done/train.go:184-189`) immediately returns `trainUnavailable` and `zn done` falls back to the direct path. Add a unit test in `z-nile/go/internal/mergetrain/train_test.go` and wire/client refusal mapping coverage in `z-nile/go/internal/livecmd/train_test.go`.

Erred: zz-execute
Upstream: z-design

### F4 [medium] On the train path without a proof-cache hit, `gateOn` omits `--base` when `curSurface == forkSurface`, diffing speculative slot `k` against `origin/main` (`M_0`) instead of `base` (`S_{k-1}`)

Where: `z-nile/go/internal/cmd/done/done.go:554-565,744-749`, `z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:457-460`.

Evidence: Running a two-project train probe (`pickman` and `asteroids` in `z-nile/projects.toml`, `ZN_PROOF_CACHE=off`) where slot 1 (`R0001` in `pickman`) wrote `pickman/broken.luau` and failed after slot 2 (`R0002` in `asteroids`, touching only `asteroids/good.luau`) checked its speculative tree logged:
`start 2 698925f87220fd69e0f47f667c30a9d246edbfaa args=[--affected] changed=[...,asteroids/good.luau,pickman/broken.luau,...]`
`end 2 698925f87220fd69e0f47f667c30a9d246edbfaa contaminated-by-slot-1`
and `R0002` exited `1` (`train: R0002 failed: the affected gate fails on 698925f...`) instead of re-queueing and landing after `R0001` failed.

Critique: On the direct path, `mergedOnto` is `origin/main`, so when `deliveryutil.DoneNeedsBase(forkBase, mergedOnto, forkSurface, curSurface)` is `false` (upstream commits only touched projects outside this raft's blast radius, `curSurface == forkSurface`), running `bash z-nile/check.sh --affected` with no `--base` diffs `HEAD` against `origin/main == mergedOnto`, isolating this raft's own changes. On the train path, slots verify in parallel before upstream slots push: for slot `k > 0`, `HEAD` is `S_k` (first parent `base = S_{k-1}`), while `origin/main` in slot `k`'s worktree is still `M_0` (`mergedOnto != originMainSHA`). Omitting `--base` causes `watchmap.ChangedFiles` inside `z-nile/check.sh --affected` to diff `M_0..S_k`, sweeping in every file changed by upstream speculative slots `0..k-1`.

Consequences: Across `k` queued rafts in disjoint projects without a proof-cache hit (`ZN_PROOF_CACHE=off` or a missed receipt), downstream slots re-run every upstream slot's project gates (`O(k²)` gate work), and if an upstream slot in an unrelated project has a failing check that finishes after the downstream slot's parallel check sees it, `T6` permanently fails and rolls back the healthy downstream raft instead of re-queueing it (`AC2`).

Recommendation: In `gateOn` (`z-nile/go/internal/cmd/done/done.go:557-561`), when `!deliveryutil.DoneNeedsBase(forkBase, mergedOnto, forkSurface, curSurface)`, check `originMainSHA, _ := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/main")`; if `mergedOnto != "" && originMainSHA != "" && mergedOnto != originMainSHA`, pass `"--base", mergedOnto` to `z-nile/check.sh --affected`, and keep no `--base` when `mergedOnto == originMainSHA` (preserving `z-nile/tests/acceptance/c0488/done-cas-skip.spec.luau:320-322` on the direct path and `f0619`'s `ac3_verify_test.go:46` `contains(l, "--affected")`). Add a regression test in `z-nile/go/internal/cmd/done/` covering parallel train verification of two disjoint-project rafts.

Erred: zz-execute
Upstream: z-design

### F5 [low] Unreachable `pushed` branch with empty `spec` in `landOnTrain`, and unlocked `t.closed` gap in `Train.Report`

Where: `z-nile/go/internal/cmd/done/train.go:180,221,233-235`, `z-nile/go/internal/mergetrain/train.go:155-190`.

Evidence: In `z-nile/go/internal/cmd/done/train.go`, `pushed` is set only at line `221`, inside `if ok { pushed = true ... return trainOutcome{kind: trainLanded, spec: l.Spec} }` (lines `219-227`), which always returns on line `226`. Lines `233-235` (`if pushed { return trainOutcome{kind: trainLanded} }`) are therefore unreachable — and omit `spec`, which `done.go:788` passes to `git checkout --quiet --detach out.spec`. Separately, `Train.Report` (`z-nile/go/internal/mergetrain/train.go:156-189`) checks `t.closed` at line `157`, unlocks `t.mu` at line `167` across git I/O (`t.remote` / `Parents`), and re-locks `t.mu` at line `185` without re-checking `if t.closed { return ErrClosed }` (unlike `Train.Enqueue` at line `128`).

Critique: Both are minor cleanup/consistency items spotted during the `code-simplify` and concurrency audit.

Consequences: Dead state in `landOnTrain` obscures control flow (and would pass an empty `spec` to `git checkout --detach` if a `break` were ever introduced above line `226`); a `Report` racing with `Train.Close()` returns `ErrStale` and pokes a closed train instead of returning `ErrClosed`.

Recommendation: Remove `pushed` and lines `233-235` from `z-nile/go/internal/cmd/done/train.go`, and add `if t.closed { return ErrClosed }` after `defer t.mu.Unlock()` in `Train.Report` (`z-nile/go/internal/mergetrain/train.go:186`).

Erred: zz-execute
Upstream: none

## Code and design checks

- **Correctness & comprehension**: Read all 39 source/test files in `git diff origin/main...HEAD` and all sequestered tests in full; verified data flow across `gitx` -> `mergetrain` -> `wire`/`livecmd` -> `cmd/done` -> `dispatch`/`cmd/dispatch` and `d0668`'s hot-index tests. Issues recorded in `F1`–`F5`.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- ':(glob)**/issues/**/check.sh' ':(glob)**/issues/**/acceptance/**' ':(glob)**/rafts/**/check.sh'` shows only `A .trackers/z-nile/issues/active/d0668/check.sh` (new emergent defect `d0668`) and `A .trackers/z-nile/issues/active/f0619/acceptance/watch.txt` (generated by `./zn finish` matching layer 1's 37 non-test/non-doc source paths). No pre-existing sequestered file was edited.
- **Weak tests**: Audited `f0619/acceptance/*_test.go`, `d0668/check.sh`, and package test suites (`gitx`, `mergetrain`, `wire`, `livecmd`, `cmd/done`, `dispatch`, `cmd/dispatch`, `cmd/guardutil`, `cmd/query`, `cmd/work`). Assertions test concrete behavioral state; the two integration blind spots (`dispatchRun` running with `ZN_LIVE=off` and single-project `gateStub` in `AC2`/`AC3`) are covered by `F2` and `F4`.
- **Design adherence & design-mode audit**: Checked `./zn capture f0619` against `f0619.md` and `d0668.md`. Audited `f0619`'s unapproved round-3 design review (`design-review-003.md` / `design-refute-003.md`, `guesses.md` G18): `design-review-003` F1 (emergent top-layer branch resolution on `origin`, `watch.txt` handling, draft run-PR handling) and F2 (`BoundOnMain` recovery on non-zero exit or timeout, `TestRunGateLandingLimit`) are properly resolved in the design and implementation (`F1` above captures the `gittest.Env` assumption from `design-review-003.md:20`). Audited emergent `d0668` (`risk: easy`, `fixes: [f0617]`, no `design-review-NNN.md`) with design-mode checks: root cause, minimal 2-line fix (`gittest.Env(t, "ZN_LIVE=")`), and fenced `check.sh` pass all checks; no `Level:` raise is needed for `d0668` or `f0619`.
- **Architecture rules (`zz-arch`)**: `internal/mergetrain` has zero `internal/cmd/*` or third-party imports; pure queue transitions (`mergetrain/state.go`) are separated from git/clock adapters (`mergetrain/ops.go`, `gitx/plumbing.go`); `deliveryutil.BoundOnMain` is a single shared reader; `go run ./cmd/sigguard .` passes. The swallowed `remote.Err` in `q.enqueue` is reported in `F3`.
- **Performance**: Speculative replay uses object-only `git merge-tree --write-tree` and `git commit-tree` with post-push PR reconciliation off the critical path; the `O(k²)` disjoint-project gate re-run when `!proofMatched` is reported in `F4`.
- **Repository safety**: `mergetrain` never mutates refs, `HEAD`, index, working tree, or git config; `.cache/f0619` is registered in `z-nile/tests/lib/cachepaths.luau` (`PER_SPEC`); `PICKMAN_FENCE_SPECS` and `PICKMAN_TEST_FENCE` remain blocked from `<root>/.cache/live`.
- **Lessons & ruling line (`f0453`)**: Searched `./zn lessons`; `f0619/guesses.md` records `G1`–`G18` (`Guess (prep)`, no `Owner ruling` lines fabricated), and `R0338.md` carries `Lands: approved` (`origin/main:z-nile/settings.toml` has `pre_code_approval = "off"`, `lessons_harvest = "suspended"`).
- **Bounded commands**: Every poll and subprocess wait in `f0619/check.sh`, `d0668/check.sh`, `R0338/check.sh`, `f0619/acceptance/*_test.go`, `mergetrain`, `done/train.go`, and `cmd/dispatch/land.go` has an explicit finite timeout or iteration bound.
- **Overrides & regressions**: `Overrides: none` on both tickets; verified `c0117/docs.spec.luau`, `c0614/guards-and-docs.spec.luau`, and `c0488/done-cas-skip.spec.luau` pins remain intact and root `.models.toml` is unchanged against `origin/main`.
- **Mutants**: `origin/main:z-nile/settings.toml` suspends `[gate] mutants = "suspended"`; `.trackers/z-nile/issues/active/f0619/mutants.md` nonetheless records 13 killed mutants across `R1`–`R9` against real, failing test assertions.
- **Trace**: Filled `.trackers/z-nile/rafts/active/R0338/trace.md` at `Commit: d329a43a5941ebc273a8fe333be90b419ee10f2a` and verified `./zn trace R0338 --check` (`ok: R0338`).

## Judged criteria (final mode)
none

Verdict: changes
