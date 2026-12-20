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
