## 2026-12-20, f0598, step

### Decided and why
- Implemented all `f0598` Go code, guard rule, unit tests, golden/watch updates, and doc edits per design.
- Stopped at AC6 instead of editing `z-nile/tests/acceptance/c0585/monitor.spec.luau` (promoted spec pinned whole by `c0599/c0585-narrow.spec.luau`) or weakening `cmd/zn/main.go:withLauncher` (pinned by `TestTheLauncherNamesTheCheckout` in `front_test.go:182-225`).
- Left `mutants.md` unbuilt because `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.

### Done and left
- Done: `wait.go`, `wait_test.go`, `checkOne` extraction in `approve.go`/`batch.go`, `Options.RunSync` in `walk.go` and `cmd/zn/wave_b3.go`, `cmd/zn/main.go` usage, `golden-approve__walk.txt`, `live-cli.watch.txt`, `boundcmd.go` + `boundcmd_test.go`, `AGENTS.md`, `z-nile/skills/zz-rules/SKILL.md`.
- Done: `./zn check f0598` passed AC1, AC2, AC3, AC4, AC5, and in AC6 passed `gofmt`, `go vet`, `sigguard`, `approve -race`, `cmd/zn`, `boundcmd`, `modtest`, `porttest`, `c0692`, `c0476/agents-md.spec.luau`, `c0560/{docs,hook,poll-fixture}.spec.luau`, and `c0585/docs.spec.luau`.
- Left: resolve `c0585/monitor.spec.luau`'s `runWait` invoking `{TOP}/zn` (see `questions.md`), re-run `./zn check f0598` (AC6) and `z-nile/check.sh --affected`, run `./zn finish f0598`, trace skeleton, final review, and `./zn done R0380`.

### Key files
- `z-nile/go/internal/cmd/approve/wait.go`, `wait_test.go`, `approve.go`, `batch.go`, `walk.go`
- `z-nile/go/cmd/zn/wave_b3.go`, `main.go`, `front_test.go`
- `z-nile/go/internal/boundcmd/boundcmd.go`, `boundcmd_test.go`
- `z-nile/go/internal/porttest/testdata/port/golden-approve__walk.txt`, `z-nile/tests/tooling/live-cli.watch.txt`
- `AGENTS.md`, `z-nile/skills/zz-rules/SKILL.md`
- `z-nile/tests/acceptance/c0585/monitor.spec.luau`, `z-nile/tests/acceptance/c0599/c0585-narrow.spec.luau`

### Tried and failed
- Initial `TestRunWaitLoop_RemoteIntervalAndBounds/failing_between-tick_sync_refreshes_prevSnap_to_avoid_spin` failed because `Sleep` unconditionally reset `snap = "v2"` (and then only checked `snap == "v1"` after `t=0` sync changed it); fixed using `ticks == 1`.
- Do not change `cmd/zn/main.go:withLauncher` to ignore `ZN_LAUNCHER_TOP` for `approve --wait`; `front_test.go:TestTheLauncherNamesTheCheckout` explicitly pins that `{TOP}/zn` runs in the shim's checkout even from another repository.

## 2026-12-20, f0598, step

### Decided and why
- Restacked onto `origin/main` (`c6c3289db2`, containing Option 1 fix `c0721`/`R0386`), resolved `wave_b3.go`, ran `z-nile/check.sh --affected` (`GATE PASSED`, 339.7s), finished `f0598`, ran final review rounds 1 and 2 (`gemini-4-neon-high`, `Verdict: approve`, zero remaining findings), restacked onto `52e59da0a7` (`R0374`/`f0602`), resolved `boundcmd_test.go`, and ran `./zn done R0380 --stage`.
- Stopped immediately per the red-`main` rule when `./zn done R0380 --stage` failed on the merged tree containing `R0359` (`c0194`, `d7b0f9c809`, landed at 09:51:06 right as staging began), without editing `pickman/`, `fence.luau`, or `repo-fence.spec.luau`.

### Done and left
- Done: `f0598` built, finished (`0585cd6f43`), approved (`f0598 approved e44e8dafb7b2`), final-reviewed (`final-review-001.md` F1/F2 fixed in `3cecfc4db`, `final-review-002.md` `Verdict: approve`), `harvest.md` recorded, `trace.md` updated (`./zn trace R0380 --check` -> `ok: R0380`), `R0380/check.sh` 3/3 RC PASS.
- Done: In `done --stage`, `R0380/check.sh` (3/3), `format`, `lint`, `types`, `skills`, `doctor --parity`, `gofmt`, `go vet`, `go test` (all packages ok), and `go build` (`znlive`, `zn`) all passed; `git merge-tree origin/main HEAD` exits `0` (clean merge with `d7b0f9c809`).
- Done: Isolated the 4 failing `pickman` specs (11/1430 cases) to `c0194` (`d7b0f9c809`): `pickman/tests/acceptance/c0015/deploy-cli.spec.luau` (1 fail), `deploy-e2e.spec.luau` (3 fails), `c0064/deploy.spec.luau` (6 fails) — all exercising `pickman/scripts/deploy-beta.luau`, which `c0194` changed to call `zn tmp new deploy-beta` — and `pickman/tests/meta/fence.spec.luau` (`z-nile/tests/tooling/repo-fence.spec:277: expected true, got false`, the exact `.cache/.tmp` regex assertion added by `c0194` in `d7b0f9c809`). On `R0380` based on `52e59da0a7` (without `c0194`), all 4 specs pass 26/26.
- Left: once `origin/main` is green (fix or revert `R0359`/`c0194`), run `./zn done R0380 --stage` (or `./zn restack R0380` if needed) and `./zn done R0380`.

### Key files
- `.trackers/z-nile/rafts/active/R0380/{final-review-001.md,final-refute-001.md,final-review-002.md,harvest.md,trace.md}`
- `z-nile/go/internal/cmd/approve/{wait.go,wait_test.go}`
- `z-nile/go/internal/boundcmd/boundcmd_test.go`
- `d7b0f9c809`: `pickman/scripts/deploy-beta.luau`, `z-nile/tests/lib/fence.luau`, `z-nile/tests/tooling/repo-fence.spec.luau`

### Tried and failed
- `./zn done R0380 --stage` failed (rolled back) against `origin/main` `d7b0f9c809` (`R0359: bind c0194`) with `1419 passed, 11 failed, 209 spec files` in `pickman`. Do not patch `pickman/scripts/deploy-beta.luau`, `fence.luau`, or `repo-fence.spec.luau` inside `R0380`.
- Note: `z-nile/go/internal/cmd/trace/trace.go:isTrackerFileOf` rejects `harvest.md` as a post-finish commit; `harvest.md` is already folded into the `f0598` finish commit.
- Note: before running `./zn restack R0380` on a layer with post-finish `./zn commit` pushes, `refs/zn/pushed/R0380/1/f0598` lags behind `origin/R0380/1/f0598`; check `git reflog refs/remotes/origin/R0380/1/f0598` and update `refs/zn/pushed/R0380/1/f0598` per `zz-execute/lessons/restack-takes-own-commit-pushes-for-foreign.md`.
- Note: `data.kalloc.1024` reached `8601129` elements during `done --stage` (warning 5M, refuse 10M); a reboot will be needed soon.
