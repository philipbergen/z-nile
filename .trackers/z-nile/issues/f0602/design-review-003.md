# Review 003: f0602 (design mode)
Inputs: HEAD 3197410b2e55a73809b1f532ce5a55dc6ee02a09; stage base f7d5548177f1ddef6ef85862967f480771db60fd; `.cache/plumbing/f0602/.trackers/z-nile/issues/f0602/{design-review-002.md,design-refute-002.md,f0602.md,guesses.md,harvest.md,check.sh,acceptance/stack_test.go}`

Round 2 resolution summary: Round 2 F1 items 1 (`TestAC1`) and 3 (`TestAC4`), and Round 2 F2 clauses for AC1, AC3, AC4, AC5, AC6, and AC7 are fixed cleanly. Round 2's edits to `TestAC2` exposed an interaction with `stageproof.Matches` that breaks `TestAC2` on a conformant implementation and causes an infinite re-staging loop in `workwalk.go` (F1 below), and left `TestAC2`'s `CollectHot` parity probe vacuously skipping on every run (F2 below).

### F1 [high] `stageproof.Matches` invalidates `R0010.Staged` as soon as `ready R0020` advances `origin/main`, breaking `TestAC2` and looping `work next --optimistic` on `stage`
Where: `.cache/plumbing/f0602/.trackers/z-nile/issues/f0602/acceptance/stack_test.go:754-773,812-823`; `f0602.md` Design item 14 (`workwalk.go`); `z-nile/go/internal/cmd/work/workread.go:993-1002`; `z-nile/go/internal/stageproof/stageproof.go:257-265`
Evidence:
1. `stageproof.Matches` (`stageproof.go:261`) requires exact `proof.Main == mainSHA`, where `workread.go:993-1002` reads `refs/remotes/origin/main` as `mainSHA`.
2. In `TestAC2` lines 754–770:
   - Line 754 calls `f.buildWaitingRaft("R0010", ..., true)`, running `done R0010 --stage` and pinning `R0010`'s `staged.md` to the `origin/main` SHA right after `ready R0010`.
   - Line 766 runs `f.mustZN(f.main, "ready", "R0020", "--on", "R0010", "--optimistic")`, which publishes `tracker: ready R0020` onto `origin/main` and advances `refs/remotes/origin/main`.
   - Now `stageproof.Matches` returns `false` for `R0010`, so `R0010.Staged` becomes `false` and `ForRaft(R0010, nil)` returns `Action: "stage"`.
   - At line 769 (`work next pipeline --optimistic`), Design item 14 step 2 ("If any active raft in `in.Tributary` has an actionable step `implement`/`rework`/`finish`/`restack`/`trace`/`final-review`/`stage`/`done`, return it first") sees `R0010`'s `stage` action and returns `stage` for `R0010` instead of `wait` naming `stack resolve`, failing line 770.
3. In `TestAC2` lines 812–823 (`f2` forked tributary):
   - Line 816 stages `R0010` against `origin/main`, then line 817 (`ready R0020`) advances `origin/main`, immediately invalidating `R0010.Staged`.
   - At line 819 (`work next pipeline --optimistic`), Design item 14 step 2 again returns `stage` for `R0010` instead of `wait`, failing line 820.
4. Beyond `TestAC2`, the same interaction breaks real continuous optimistic stacking: right after `work next pipeline --optimistic` tells the worker to run `ready R0020 --on R0010 --optimistic`, that `ready` commit advances `origin/main`, making `R0010.Staged == false`; the very next `work next pipeline --optimistic` call returns `done R0010 --stage` instead of `start R0020`, and running `done R0010 --stage` pushes a new `R0010: stage` commit onto `R0010/1/c0010` *after* `R0020` already branched from `R0010`, repeating on every subsequent `ready` commit anywhere in the repo.
Critique: Simply re-running `done R0010 --stage` in `TestAC2` would only paper over the real runtime bug (and is impossible for `R0010` once `R0020` is stacked on it without moving `R0010`'s tip past `R0020/base`). Conversely, skipping `stage` for the unstacked `TributaryTip` would skip pre-approval staging on the base raft before the first optimistic stack.
Consequences: Ordering fork detection before step 2 and skipping `Action == "stage"` for non-tip active rafts (any active raft that already has an active child stacked `On:` it) solves both the runtime loop and `TestAC2`:
- A sole/tip raft (`R0010` before `R0020` is readied) still runs `trace`, `final-review`, and `stage` before `work next --optimistic` stacks `R0020` on it.
- Once `R0020` is readied `On: R0010`, `R0010` is no longer the tip, so `origin/main` moving no longer loops `work next --optimistic` on `done R0010 --stage` or mutates `R0010`'s layer branch beneath `R0020` (when `R0010` later lands, `done R0010` simply runs the affected gate normally if `staged.md` is stale).
- A non-tip raft with open `rework`, `implement`, `finish`, `restack`, `trace`, `final-review`, or `done` still surfaces immediately in step 2 (preserving `TestAC4`'s `rework` on `R0010`).
- A forked tributary (`len(tip.Ambiguous) > 0`) stops with `wait` immediately instead of staging or building inside a broken fork.
Recommendation: Update `f0602.md` Design item 14 (`workwalk.go`) and Behavioral Rule 11 so that when `in.Optimistic` is true:
1. Validate explicit non-implicit `in.Tributary`.
2. Compute `tip := optstack.TributaryTip(nodes, in.Tributary)` and `holds := optstack.EffectiveHolds(...)`; if `len(tip.Ambiguous) > 0`, immediately return `wait` naming the competing tip IDs (before checking per-raft actions).
3. Check active rafts in `in.Tributary` for actionable steps (`implement`, `rework`, `finish`, `restack`, `trace`, `final-review`, `done`, and `stage` **only when `r.ID == tip.Tip`**, i.e., skip `stage` for any non-tip base raft that already has an active child stacked `On:` it), returning the first actionable step (or `wait` if another worker holds it).
4. If any raft in the tip's chain is held or has open rework, return `wait` naming the reason and recovery command (never falling through to plain `ready`).
5. On a unique finished unheld tip `T`, intercept tier-1 `nextClaimable` and tier-1 unrafted `ready` to emit `ready <R|I> --on <T> --optimistic`; only when zero active rafts exist in `in.Tributary` emit plain `ready <R|I>`.
Add unit cases in `work_test.go` covering: (a) non-tip `R0010` with `Staged == false` beneath active `R0020` advances to `R0020` (and waits on held `R0020`) rather than re-staging `R0010`, and (b) forked tributary with one `Staged == false` raft returns `wait` on fork. `TestAC2` lines 754–773 and 812–823 then pass without modification.
Erred: z-design
Upstream: zz-review

### F2 [high] `TestAC2`'s `CollectHot` parity probe vacuously skips on every run (`ZN_LIVE=off`, no live server), leaving Round 2 F2 (AC2) unclosed
Where: `.cache/plumbing/f0602/.trackers/z-nile/issues/f0602/acceptance/stack_test.go:95-100,114-140,781-810`; `z-nile/go/internal/cmd/work/hot.go:106-112`; `z-nile/go/internal/cmd/work/hot_parity_test.go:121-165`
Evidence:
1. `runOverlayProbe` (`stack_test.go:130`) initializes the probe environment via `cleanEnv("", dir)`, which explicitly sets `"ZN_LIVE=off"` (`stack_test.go:97`). No `wire.Server` or `trackerindex` socket is started in `parityProbe` (`stack_test.go:781-810`).
2. `work.CollectHot` (`hot.go:106-112`) calls `stateutil.CallLiveIndex`, which returns `(nil, false)` whenever `ZN_LIVE=off` or no live socket is reachable.
3. Line 790 of `acceptance/stack_test.go` writes `if !ok { t.Skip("hot index unavailable offline") }`. Because `go test` exits `0` on `t.Skip`, the probe skips unconditionally on every execution without ever running `CollectHot` or comparing `Optimistic` and `StackHold`.
4. Additionally, `parityProbe` passes `"pipeline"` (a tributary name) as `asked` to `Collect`/`CollectHot` instead of `""` (how `work/cmd.go:213-220` calls them for a tributary), and never asserts that `cr.Optimistic == true && cr.StackHold != ""`, so two empty/zero values would falsely compare equal.
Critique: Deleting all `f0602` edits to `trackerindex/{types.go,index.go}` and `work/hot.go` still passes `TestAC2` (`check.sh` AC2), violating `zz-test/no-vacuous-pass` and leaving the explicit `"keeps Collect and CollectHot in parity"` clause of AC2 untested.
Consequences: `z-nile/go/internal/cmd/work/hot_parity_test.go:121-165` already shows the self-contained, repo-safe in-process pattern (`trackerindex.New` + `net.Listen("unix", where.ClientSocket(liveDir))` + `wire.Server` serving `IndexWork`, with `ZN_LIVE=` cleared and `ZN_LIVE_DIR=liveDir`). Note that macOS caps Unix domain socket paths at 104 bytes, so `liveDir` should be created with `os.MkdirTemp("", "znl-")` (which sits under `check.sh`'s `TMPDIR` inside `.cache/`, cleaned up via `defer os.RemoveAll`) rather than inside `t.TempDir()`'s long test-name subdirectory.
Recommendation: Replace `parityProbe` in `acceptance/stack_test.go:781-810` with an in-process `trackerindex.New` + `wire.Server` (`IndexWork`) probe modeled on `z-nile/go/internal/cmd/work/hot_parity_test.go:121-165`:
1. Start `wire.Server` on a short temp unix socket `liveDir` (cleaned up on defer) backed by `trackerindex.New(trackerindex.Config{RepoRoot: repo, Bus: &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: runEnv}, Env: runEnv})`.
2. Build `runEnv` with `ZN_LIVE=` (overriding `cleanEnv`'s `ZN_LIVE=off`) and `ZN_LIVE_DIR=` + `liveDir`.
3. Call `work.Collect(ctx, ge, "")` and `work.CollectHot(ctx, ge, "")`; **fail** (`t.Fatalf`, never `t.Skip`) if `!ok`.
4. Assert `cok && hok`, positive values `cr.Optimistic && cr.StackHold != ""`, and exact parity `cr.Optimistic == hr.Optimistic && cr.StackHold == hr.StackHold` for `R0020`.
Lesson: zz-test/no-vacuous-pass
Erred: zz-test
Upstream: z-design

Verdict: changes
