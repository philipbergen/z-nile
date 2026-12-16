# Trace: R0308

Commit: 10d6a48e2324e383cbfe55382268262f4212d585

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0634:P1: When an in-process Go test calls `autostartLiveDaemon` (`z-nile/go/internal/cmd/stateutil/liveemitter.go`) or `livecmd.autostart` (`z-nile/go/internal/livecmd/autostart.go`) without `ZN_LIVE_BIN`, `os.Executable()` resolves to the `*.test` binary, which ignores `live serve` arguments and recursively re-executes the test suite in detached sessions. |  |  |  |
| d0634:P2: On macOS hosts where `HOME` is overridden to a temporary test directory, `/usr/bin/git` (`xcrun` shim) spawns `xcodebuild -license check` on every `git` invocation, adding ~538ms per call and thousands of concurrent processes under parallel tests. |  |  |  |
| d0634:S1: Refuse `os.Executable()` live-daemon autostart in `z-nile/go/internal/cmd/stateutil/liveemitter.go` and `z-nile/go/internal/livecmd/autostart.go` whenever `testing.Testing()` is true or the executable basename ends with `.test`, returning `LiveUnavailable` unless `ZN_LIVE_BIN` names an explicit non-`.test` daemon binary, and include orphaned `go-build*/*.test` binaries in `./zn reap`'s orphan table. |  |  |  |
| d0634:S2: Prefer the real Mach-O `git` binary (`/Library/Developer/CommandLineTools/usr/bin/git` or `/Applications/Xcode.app/Contents/Developer/usr/bin/git`) ahead of `/usr/bin/git` on Darwin in `zn`, `z-nile/check.sh`, `z-nile/lib/fence.sh`, `z-nile/engine/dispatcher.luau`, and Go `gitx`/`host`/test helpers whenever `/usr/bin/git` is Apple's `xcrun` shim and a real developer-dir `git` binary exists. |  |  |  |
| d0634:AC1: `stateutil` refuses `os.Executable()` live-daemon autostart whenever `testing.Testing()` is true or the executable basename ends with `.test`, returning `LiveUnavailable` (`3`) without opening `daemon.log` or spawning a child, and refuses `.test` `ZN_LIVE_BIN` while still executing explicit non-`.test` `ZN_LIVE_BIN`. |  |  |  |
| d0634:AC2: `livecmd.autostart` refuses `os.Executable()` live-daemon autostart whenever `testing.Testing()` is true or the executable basename ends with `.test`, returning `ExitUnavailable` (`3`), unless `ZN_LIVE_BIN` names an explicit non-`.test` daemon binary; `.test` `ZN_LIVE_BIN` is refused, and production `znlive` autostart remains unchanged. |  |  |  |
| d0634:AC3: `./zn reap` (both `z-nile/engine/reap.luau` and `z-nile/go/internal/cmd/reap/reap.go`) includes orphaned `go-build*/*.test` binaries in its orphan table and ownerless chain (including detached `cmd.Dir = "/"` autostart daemons scoped via executable path or `--dir`) while keeping live `go test` processes, young orphans, non-`go-build` `.test` binaries, argument-only mentions, and out-of-scope processes untouched. |  |  |  |
| d0634:AC4: `z-nile/lib/gitpath.sh`, `zn` (including `bash zn`), `z-nile/check.sh`, and `z-nile/lib/fence.sh` prefer `/Library/Developer/CommandLineTools/usr/bin/git` or `/Applications/Xcode.app/Contents/Developer/usr/bin/git` ahead of `/usr/bin/git` on Darwin whenever `/usr/bin/git` is Apple's `xcrun` shim (`1 .. 1048576` bytes containing `libxcselect.dylib` or `com.apple.dt.xcode_select.tool-shim`) and a real developer-dir `git` exists, preserving earlier `PATH` entries, degrading gracefully in partial-copy fixtures omitting `gitpath.sh`, protecting `z-nile/lib/gitpath.sh` in light-path rules, and leaving `PATH` untouched when `/usr/bin` is absent, on non-Darwin, or when `/usr/bin/git` is not a shim. |  |  |  |
| d0634:AC5: `z-nile/engine/dispatcher.luau` and Go `z-nile/go/internal/cmd/dispatch/step.go` set `ZN_REAL_GIT` and step `PATH` to prefer the real Mach-O developer-dir `git` ahead of `/usr/bin/git` on Darwin while keeping `z-nile/bin` first and preserving any earlier `git` on `PATH`. |  |  |  |
| d0634:AC6: Go `gitx`, `host`, `gittest`, `cli`, `stateutil`, `guardutil`, `projects`, `cmd/zn` (including `appendRokitBin` / `gitRepoTop` without `PATH` and `init.go:lookPathInEnv`), and test helpers prefer the real Mach-O developer-dir `git` ahead of `/usr/bin/git` on Darwin whenever `/usr/bin/git` is Apple's `xcrun` shim and a real developer-dir `git` exists, without overriding earlier `PATH` entries, altering `host.CleanPath`, or injecting `git` when `/usr/bin` is absent. |  |  |  |
| d0634:AC7: none |  |  |  |
| d0634:AC8: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh |  |
| z-nile/engine/dispatcher.luau |  |
| z-nile/engine/light.luau |  |
| z-nile/engine/reap.luau |  |
| z-nile/go/cmd/zn/init.go |  |
| z-nile/go/cmd/zn/install.go |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/cmd/zn/main_test.go |  |
| z-nile/go/cmd/zn/workui.go |  |
| z-nile/go/internal/cmd/cli/env.go |  |
| z-nile/go/internal/cmd/closecmd/closecmd_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go |  |
| z-nile/go/internal/cmd/dispatch/step.go |  |
| z-nile/go/internal/cmd/fold/fold_test.go |  |
| z-nile/go/internal/cmd/guardutil/modelpreflight.go |  |
| z-nile/go/internal/cmd/guess/guess_test.go |  |
| z-nile/go/internal/cmd/metrics/metrics_test.go |  |
| z-nile/go/internal/cmd/model/modelguard_test.go |  |
| z-nile/go/internal/cmd/newcmd/newcmd_test.go |  |
| z-nile/go/internal/cmd/provenance/provenance_test.go |  |
| z-nile/go/internal/cmd/reap/reap.go |  |
| z-nile/go/internal/cmd/reap/reap_test.go |  |
| z-nile/go/internal/cmd/recombine/recombine_test.go |  |
| z-nile/go/internal/cmd/record/record_test.go |  |
| z-nile/go/internal/cmd/release/release_test.go |  |
| z-nile/go/internal/cmd/rework/rework_test.go |  |
| z-nile/go/internal/cmd/run/run.go |  |
| z-nile/go/internal/cmd/spend/spend_test.go |  |
| z-nile/go/internal/cmd/spendutil/spendutil_test.go |  |
| z-nile/go/internal/cmd/stateutil/execenv.go |  |
| z-nile/go/internal/cmd/stateutil/liveemitter.go |  |
| z-nile/go/internal/cmd/stateutil/liveemitter_test.go |  |
| z-nile/go/internal/cmd/stateutil/stateutil_test.go |  |
| z-nile/go/internal/cmd/status/status_test.go |  |
| z-nile/go/internal/cmd/unfold/unfold_test.go |  |
| z-nile/go/internal/cmd/who/who_test.go |  |
| z-nile/go/internal/gittest/gittest.go |  |
| z-nile/go/internal/gittest/gittest_test.go |  |
| z-nile/go/internal/gitx/darwingit.go |  |
| z-nile/go/internal/gitx/env_test.go |  |
| z-nile/go/internal/gitx/plumbing.go |  |
| z-nile/go/internal/host/front_test.go |  |
| z-nile/go/internal/host/host.go |  |
| z-nile/go/internal/host/host_test.go |  |
| z-nile/go/internal/livecmd/autostart.go |  |
| z-nile/go/internal/livecmd/livecmd_test.go |  |
| z-nile/go/internal/payload/payload.go |  |
| z-nile/go/internal/porttest/port_golden_test.go |  |
| z-nile/go/internal/projects/atenv_test.go |  |
| z-nile/go/internal/projects/projects.go |  |
| z-nile/go/internal/publish/redact_test.go |  |
| z-nile/go/internal/release/publish.go |  |
| z-nile/go/internal/setup/setup_test.go |  |
| z-nile/lib/fence.sh |  |
| z-nile/lib/gitpath.sh |  |
| zn |  |
