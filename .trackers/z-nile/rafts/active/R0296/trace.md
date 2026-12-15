# Trace: R0296

Commit: cd993e7a51ce9710fd5e2d8e7f4f674ea922247b

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0603:P1: On 2026-12-14 `modelstep.test` sent SIGTERM to every process of the owner's login session, because a worker's mutant disabled the `pgid <= 1` guard in R0286's `TestDriveKillsGroup`, which makes real `KillGroup(1)` and `KillGroup(-1)` calls, and Go tests and mutant runs have no signal jail. |  |  |  |
| d0603:S1: Run Go and Luau mutant runs in a signal-confining sandbox (`pickman_signal_jail --require`) that denies signals outside the sandbox and refuses to start where signal confinement cannot be enforced, while the gate's `go test` stage runs inside that signal jail on macOS and otherwise runs backed by the static AST check; add one canonical Go signal guard (`internal/proc`) with an injectable signal function that refuses target PIDs and process-group IDs of 1 or less, route `internal/proc/bounded.go`, `internal/lunepin/lunepin.go`, `cmd/zn/main.go` (preserving `stopOwnGroup`'s intentional group-0 stop) and their shell lifelines through that guard, and make `cmd/zn`'s terminal and signal tests (`front_round4_test.go`, `front_round5_test.go`, `front_round6_test.go`) jail-compatible and guarded; add a static `go/ast` gate check over `z-nile/go/` that fails any production `.go` or `*_test.go` file making an unguarded `syscall.Kill` or shell group-kill call or passing a target of 1 or less without an injected recording signal function (blocking `R0286`'s `modelstep` and `watchcmd_test.go` until patched onto the guard); and update the `zz-execute`, `zz-review` and `zz-test` skills and the `children-need-a-lifeline` lesson. |  |  |  |
| d0603:AC1: `pickman_signal_jail` in `z-nile/lib/fence.sh` validates CLI flags, detects an already-confining outer sandbox, refuses `--require` on non-macOS without running the command, runs non-`--require` on non-macOS with `PICKMAN_SIGNAL_JAIL=none`, and verifies `fence.luau`'s signal rule, `run.luau`'s `require("./lib/fence").enter()`, checkout containment and sibling-home `z-nile/tests/run` forwarding, and peeled env/flag safety before delegating bare, env-prefixed, or sibling-home `lune run tests/run`. |  |  |  |
| d0603:AC2: On macOS outside any sandbox, `pickman_signal_jail --require` enters a signal-confining sandbox that blocks `kill -0 <outside>`, `kill -URG <outside>`, and `kill -URG -1` from reaching an outside process, permits signalling children started inside the sandbox and `chmod` setuid/setgid bits, delegates live unjailed `lune run tests/run` with `PICKMAN_SIGNAL_JAIL=tests-run-sandbox`, and refuses to start inside a real file-only outer sandbox that does not confine signals (on non-macOS, refuses `--require` and falls back to `none` without `--require`). |  |  |  |
| d0603:AC3: `z-nile/go/internal/proc` provides the canonical signal guard (`SignalPID*`, `SignalGroup*`, `KillGroup*`, `ProbePID*`, `ProbeGroup*`, `StopOwnGroup*`), kernel `Inspect`/`IsStopped`/`ParseLinuxProcStat`, and guarded shell lifeline scripts; `<= 1` refusals (`<= 0` for `ProbePID`), `KillGroup` grace/`ESRCH`, `StopOwnGroupWith`, lifeline exit-2 guards, `Inspect`/`IsStopped`, and `ParseLinuxProcStat` are proven by sequestered Go assertions without real `syscall.Kill`, and `bounded.go`, `lunepin.go`, `cmd/zn/main.go`, `internal/host/front.go`, and `cmd/zn/front_round{5,6}_test.go` route signals, lifelines, and process inspection through `internal/proc`. |  |  |  |
| d0603:AC4: `z-nile/go/internal/sigguard` and `z-nile/go/cmd/sigguard` pass over `z-nile/go/` and reject unguarded `syscall.Kill` (direct, value, aliased, `SYS_KILL`/`Syscall6`, `os.FindProcess`, `os.Process{}`, `proc.StopOwnGroup` outside `cmd/zn/main.go`), unguarded shell group-kill calls (string literals, `--`, `fmt.Sprintf`, `+` concat, `exec.Command("kill", ...)`), and `<= 1` targets without a non-nil injected recording `SignalFunc` (blocking R0286's `modelstep` and `watchcmd_test.go` patterns, lowercase `killPid`, local/struct-slice tables, and `StopOwnGroupWith(nil)` while accepting patched code and `*Skill*` identifiers). |  |  |  |
| d0603:AC5: `z-nile/check.sh --plan --full --project z-nile` lists `go signal-guard:` and `go test: pickman_signal_jail`, `z-nile/check.sh` fails in `cmd/sigguard` before executing a violating Go test and runs clean Go tests inside `pickman_signal_jail` (`PICKMAN_SIGNAL_JAIL` set), and `z-nile/tests/lib/suspend.luau` includes `d0603`'s `signal-jail.spec.luau` in `suspend.GUARDS`. |  |  |  |
| d0603:AC6: `gofmt -l`, native `go vet ./...`, cross-OS `GOOS=linux GOARCH=amd64` and `GOOS=freebsd GOARCH=amd64` `go vet` on `./internal/proc ./internal/host ./internal/lunepin ./internal/where ./internal/sigguard ./cmd/sigguard`, `go run ./cmd/sigguard .`, and `pickman_signal_jail -- go test -count=1 -timeout 300s ./...` pass across all of `z-nile/go/` (including `cmd/zn`'s `front_round4/5/6_test.go`, `internal/host`'s `TestAWaitingZnSaysTheHolderIsStopped`, `internal/payload`'s `TestSpecialBitsAreComparedToo`, and `cmd/znlive`'s `TestLiveSpecsWatchEveryGoSource`). |  |  |  |
| d0603:AC7: `zz-execute`, `zz-review`, `zz-test`, and `children-need-a-lifeline.md` document `pickman_signal_jail --require`, the `fence.sh` mutant precaution, the canonical `internal/proc` signal guard with injectable recording `SignalFunc`, and the static `sigguard` gate check (preserving all existing pinned skill rules), and `./zn lessons --check` passes. |  |  |  |
| d0603:AC8: none |  |  |  |
| d0603:AC9: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh |  |
| z-nile/go/cmd/sigguard/main.go |  |
| z-nile/go/cmd/zn/front_review_test.go |  |
| z-nile/go/cmd/zn/front_round4_test.go |  |
| z-nile/go/cmd/zn/front_round5_test.go |  |
| z-nile/go/cmd/zn/front_round6_test.go |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/cmd/znlive/app_test.go |  |
| z-nile/go/cmd/znlive/autostart_test.go |  |
| z-nile/go/cmd/znlive/budget_test.go |  |
| z-nile/go/cmd/znlive/review3_test.go |  |
| z-nile/go/cmd/znlive/znlive_test.go |  |
| z-nile/go/internal/cmd/gatequeue/gatequeue.go |  |
| z-nile/go/internal/cmd/reap/cmd.go |  |
| z-nile/go/internal/host/front.go |  |
| z-nile/go/internal/host/front_round4_test.go |  |
| z-nile/go/internal/host/front_round5_test.go |  |
| z-nile/go/internal/lunepin/lunepin.go |  |
| z-nile/go/internal/lunepin/lunepin_test.go |  |
| z-nile/go/internal/proc/bounded.go |  |
| z-nile/go/internal/proc/proc_test.go |  |
| z-nile/go/internal/proc/procinfo.go |  |
| z-nile/go/internal/proc/procinfo_darwin.go |  |
| z-nile/go/internal/proc/procinfo_linux.go |  |
| z-nile/go/internal/proc/procinfo_other.go |  |
| z-nile/go/internal/proc/signal.go |  |
| z-nile/go/internal/proc/signal_test.go |  |
| z-nile/go/internal/proc/testdata/signal_probe.sh |  |
| z-nile/go/internal/sigguard/sigguard.go |  |
| z-nile/go/internal/sigguard/sigguard_test.go |  |
| z-nile/go/internal/sigguard/testdata/bad_nil_or_real.txt |  |
| z-nile/go/internal/sigguard/testdata/bad_shell_group.txt |  |
| z-nile/go/internal/sigguard/testdata/bad_signal_go.txt |  |
| z-nile/go/internal/sigguard/testdata/bad_syscall_kill.txt |  |
| z-nile/go/internal/sigguard/testdata/bad_unsafe_targets.txt |  |
| z-nile/go/internal/sigguard/testdata/good_patched.txt |  |
| z-nile/go/internal/where/where.go |  |
| z-nile/lib/fence.sh |  |
| z-nile/tests/lib/suspend.luau |  |
