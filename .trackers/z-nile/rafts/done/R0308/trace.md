# Trace: R0308

Commit: 10d6a48e2324e383cbfe55382268262f4212d585

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0634:P1: When an in-process Go test calls `autostartLiveDaemon` (`z-nile/go/internal/cmd/stateutil/liveemitter.go`) or `livecmd.autostart` (`z-nile/go/internal/livecmd/autostart.go`) without `ZN_LIVE_BIN`, `os.Executable()` resolves to the `*.test` binary, which ignores `live serve` arguments and recursively re-executes the test suite in detached sessions. | .trackers/z-nile/issues/active/d0634/d0634.md:36, .trackers/z-nile/issues/active/d0634/d0634.md:44, .trackers/z-nile/issues/active/d0634/d0634.md:58-82 | .trackers/z-nile/issues/active/d0634/check.sh:10, .trackers/z-nile/issues/active/d0634/check.sh:12, .trackers/z-nile/issues/active/d0634/acceptance/stateutil-autostart.spec.luau:158 :: AC1: stateutil refuses os.Executable() autostart in go test and rejects .test ZN_LIVE_BIN while allowing non-.test ZN_LIVE_BIN; plus livecmd-autostart.spec.luau AC2 case run by check.sh | z-nile/go/internal/cmd/stateutil/liveemitter.go:208-228, z-nile/go/internal/cmd/stateutil/liveemitter.go:352-354, z-nile/go/internal/livecmd/autostart.go:67-110, z-nile/go/internal/livecmd/autostart.go:125-128 |
| d0634:P2: On macOS hosts where `HOME` is overridden to a temporary test directory, `/usr/bin/git` (`xcrun` shim) spawns `xcodebuild -license check` on every `git` invocation, adding ~538ms per call and thousands of concurrent processes under parallel tests. | .trackers/z-nile/issues/active/d0634/d0634.md:38, .trackers/z-nile/issues/active/d0634/d0634.md:46, .trackers/z-nile/issues/active/d0634/d0634.md:102-169 | .trackers/z-nile/issues/active/d0634/check.sh:16, .trackers/z-nile/issues/active/d0634/check.sh:18, .trackers/z-nile/issues/active/d0634/check.sh:20, .trackers/z-nile/issues/active/d0634/acceptance/dispatch-gitpath.spec.luau:285 | z-nile/lib/gitpath.sh:5-149, zn:6-14, z-nile/check.sh:26-29, z-nile/lib/fence.sh:17-18, z-nile/engine/dispatcher.luau:255-389, z-nile/go/internal/gitx/darwingit.go:15-178 |
| d0634:S1: Refuse `os.Executable()` live-daemon autostart in `z-nile/go/internal/cmd/stateutil/liveemitter.go` and `z-nile/go/internal/livecmd/autostart.go` whenever `testing.Testing()` is true or the executable basename ends with `.test`, returning `LiveUnavailable` unless `ZN_LIVE_BIN` names an explicit non-`.test` daemon binary, and include orphaned `go-build*/*.test` binaries in `./zn reap`'s orphan table. | .trackers/z-nile/issues/active/d0634/d0634.md:56-100 | .trackers/z-nile/issues/active/d0634/check.sh:10, .trackers/z-nile/issues/active/d0634/check.sh:12, .trackers/z-nile/issues/active/d0634/check.sh:14, .trackers/z-nile/issues/active/d0634/acceptance/reap-gotest.spec.luau:260 :: AC3: Go internal/cmd/reap matches Luau orphan-table and chain behavior for go-build*/*.test binaries | z-nile/go/internal/cmd/stateutil/liveemitter.go:208-235, z-nile/go/internal/cmd/stateutil/liveemitter.go:352-354, z-nile/go/internal/livecmd/autostart.go:67-128, z-nile/go/cmd/zn/workui.go:35-64, z-nile/engine/reap.luau:319-370, z-nile/go/internal/cmd/reap/reap.go:357-405 |
| d0634:S2: Prefer the real Mach-O `git` binary (`/Library/Developer/CommandLineTools/usr/bin/git` or `/Applications/Xcode.app/Contents/Developer/usr/bin/git`) ahead of `/usr/bin/git` on Darwin in `zn`, `z-nile/check.sh`, `z-nile/lib/fence.sh`, `z-nile/engine/dispatcher.luau`, and Go `gitx`/`host`/test helpers whenever `/usr/bin/git` is Apple's `xcrun` shim and a real developer-dir `git` binary exists. | .trackers/z-nile/issues/active/d0634/d0634.md:102-169 | .trackers/z-nile/issues/active/d0634/check.sh:16, .trackers/z-nile/issues/active/d0634/check.sh:18, .trackers/z-nile/issues/active/d0634/check.sh:20, .trackers/z-nile/issues/active/d0634/acceptance/dispatch-gitpath.spec.luau:285 | z-nile/lib/gitpath.sh:5-149, zn:6-14, z-nile/check.sh:26-29, z-nile/check.sh:58-61, z-nile/lib/fence.sh:17-18, z-nile/engine/dispatcher.luau:255-389, z-nile/go/internal/gitx/darwingit.go:15-178, z-nile/go/internal/gitx/plumbing.go:93-110, z-nile/go/internal/host/host.go:202, z-nile/go/internal/gittest/gittest.go:131-170 |
| d0634:AC1: `stateutil` refuses `os.Executable()` live-daemon autostart whenever `testing.Testing()` is true or the executable basename ends with `.test`, returning `LiveUnavailable` (`3`) without opening `daemon.log` or spawning a child, and refuses `.test` `ZN_LIVE_BIN` while still executing explicit non-`.test` `ZN_LIVE_BIN`. | .trackers/z-nile/issues/active/d0634/d0634.md:58-65, .trackers/z-nile/issues/active/d0634/d0634.md:172-173, .trackers/z-nile/issues/active/d0634/d0634.md:295 | .trackers/z-nile/issues/active/d0634/check.sh:10, .trackers/z-nile/issues/active/d0634/acceptance/stateutil-autostart.spec.luau:158 :: AC1: stateutil refuses os.Executable() autostart in go test and rejects .test ZN_LIVE_BIN while allowing non-.test ZN_LIVE_BIN | z-nile/go/internal/cmd/stateutil/liveemitter.go:208-235, z-nile/go/internal/cmd/stateutil/liveemitter.go:352-354, z-nile/go/internal/cmd/stateutil/liveemitter_test.go:170-212 |
| d0634:AC2: `livecmd.autostart` refuses `os.Executable()` live-daemon autostart whenever `testing.Testing()` is true or the executable basename ends with `.test`, returning `ExitUnavailable` (`3`), unless `ZN_LIVE_BIN` names an explicit non-`.test` daemon binary; `.test` `ZN_LIVE_BIN` is refused, and production `znlive` autostart remains unchanged. | .trackers/z-nile/issues/active/d0634/d0634.md:67-82, .trackers/z-nile/issues/active/d0634/d0634.md:174, .trackers/z-nile/issues/active/d0634/d0634.md:296 | .trackers/z-nile/issues/active/d0634/check.sh:12 (runs livecmd-autostart.spec.luau case "AC2: livecmd.autostart refuses os.Executable() in go test, rejects .test ZN_LIVE_BIN, honors non-.test ZN_LIVE_BIN, and preserves production znlive autostart") | z-nile/go/internal/livecmd/autostart.go:67-110, z-nile/go/internal/livecmd/autostart.go:124-134, z-nile/go/internal/livecmd/autostart.go:149-151, z-nile/go/cmd/zn/workui.go:35-64, z-nile/go/internal/livecmd/livecmd_test.go:434-482, z-nile/go/cmd/zn/main_test.go:607-629 |
| d0634:AC3: `./zn reap` (both `z-nile/engine/reap.luau` and `z-nile/go/internal/cmd/reap/reap.go`) includes orphaned `go-build*/*.test` binaries in its orphan table and ownerless chain (including detached `cmd.Dir = "/"` autostart daemons scoped via executable path or `--dir`) while keeping live `go test` processes, young orphans, non-`go-build` `.test` binaries, argument-only mentions, and out-of-scope processes untouched. | .trackers/z-nile/issues/active/d0634/d0634.md:84-100, .trackers/z-nile/issues/active/d0634/d0634.md:175, .trackers/z-nile/issues/active/d0634/d0634.md:297 | .trackers/z-nile/issues/active/d0634/check.sh:14, .trackers/z-nile/issues/active/d0634/acceptance/reap-gotest.spec.luau:260 :: AC3: Go internal/cmd/reap matches Luau orphan-table and chain behavior for go-build*/*.test binaries; check.sh also runs Luau reap-gotest.spec.luau AC3 case | z-nile/engine/reap.luau:319-370, z-nile/engine/reap.luau:471-495, z-nile/engine/reap.luau:572-631, z-nile/go/internal/cmd/reap/reap.go:357-405, z-nile/go/internal/cmd/reap/reap.go:528-589, z-nile/go/internal/cmd/reap/reap.go:619-674, z-nile/go/internal/cmd/reap/reap_test.go:285-341 |
| d0634:AC4: `z-nile/lib/gitpath.sh`, `zn` (including `bash zn`), `z-nile/check.sh`, and `z-nile/lib/fence.sh` prefer `/Library/Developer/CommandLineTools/usr/bin/git` or `/Applications/Xcode.app/Contents/Developer/usr/bin/git` ahead of `/usr/bin/git` on Darwin whenever `/usr/bin/git` is Apple's `xcrun` shim (`1 .. 1048576` bytes containing `libxcselect.dylib` or `com.apple.dt.xcode_select.tool-shim`) and a real developer-dir `git` exists, preserving earlier `PATH` entries, degrading gracefully in partial-copy fixtures omitting `gitpath.sh`, protecting `z-nile/lib/gitpath.sh` in light-path rules, and leaving `PATH` untouched when `/usr/bin` is absent, on non-Darwin, or when `/usr/bin/git` is not a shim. | .trackers/z-nile/issues/active/d0634/d0634.md:104-142, .trackers/z-nile/issues/active/d0634/d0634.md:176-179, .trackers/z-nile/issues/active/d0634/d0634.md:298 | .trackers/z-nile/issues/active/d0634/check.sh:16 (runs shell-gitpath.spec.luau unit and e2e AC4 cases) | z-nile/lib/gitpath.sh:5-149, zn:6-14, z-nile/check.sh:26-29, z-nile/check.sh:58-61, z-nile/lib/fence.sh:17-18, z-nile/lib/fence.sh:91, z-nile/lib/fence.sh:283, z-nile/engine/light.luau:44, z-nile/go/internal/cmd/deliveryutil/readycheck.go:56 |
| d0634:AC5: `z-nile/engine/dispatcher.luau` and Go `z-nile/go/internal/cmd/dispatch/step.go` set `ZN_REAL_GIT` and step `PATH` to prefer the real Mach-O developer-dir `git` ahead of `/usr/bin/git` on Darwin while keeping `z-nile/bin` first and preserving any earlier `git` on `PATH`. | .trackers/z-nile/issues/active/d0634/d0634.md:144-149, .trackers/z-nile/issues/active/d0634/d0634.md:164, .trackers/z-nile/issues/active/d0634/d0634.md:299 | .trackers/z-nile/issues/active/d0634/check.sh:18, .trackers/z-nile/issues/active/d0634/acceptance/dispatch-gitpath.spec.luau:201 :: AC5: Luau dispatcher sets ZN_REAL_GIT to real Mach-O git and places developer-dir ahead of /usr/bin while preserving earlier custom git; check.sh also runs Go dispatch-gitpath.spec.luau AC5 case | z-nile/engine/dispatcher.luau:255-389, z-nile/go/internal/cmd/dispatch/step.go:566, z-nile/go/internal/cmd/guardutil/modelpreflight.go:535-551, z-nile/go/internal/gitx/darwingit.go:155-178 |
| d0634:AC6: Go `gitx`, `host`, `gittest`, `cli`, `stateutil`, `guardutil`, `projects`, `cmd/zn` (including `appendRokitBin` / `gitRepoTop` without `PATH` and `init.go:lookPathInEnv`), and test helpers prefer the real Mach-O developer-dir `git` ahead of `/usr/bin/git` on Darwin whenever `/usr/bin/git` is Apple's `xcrun` shim and a real developer-dir `git` exists, without overriding earlier `PATH` entries, altering `host.CleanPath`, or injecting `git` when `/usr/bin` is absent. | .trackers/z-nile/issues/active/d0634/d0634.md:151-169, .trackers/z-nile/issues/active/d0634/d0634.md:176-178, .trackers/z-nile/issues/active/d0634/d0634.md:300 | .trackers/z-nile/issues/active/d0634/check.sh:20 (runs go-gitpath.spec.luau case "AC6: gitx, host, gittest, stateutil, and guardutil resolve real Mach-O git ahead of /usr/bin/git on Darwin without breaking earlier PATH or CleanPath") | z-nile/go/internal/gitx/darwingit.go:15-178, z-nile/go/internal/gitx/plumbing.go:93-112, z-nile/go/internal/host/host.go:202, z-nile/go/internal/gittest/gittest.go:131-170, z-nile/go/internal/cmd/cli/env.go:66-76, z-nile/go/internal/cmd/stateutil/execenv.go:29-62, z-nile/go/internal/cmd/guardutil/modelpreflight.go:535-551, z-nile/go/internal/projects/projects.go:634-645, z-nile/go/cmd/zn/main.go:516-525, z-nile/go/cmd/zn/main.go:576, z-nile/go/cmd/zn/init.go:191-206 |
| d0634:AC7: none | .trackers/z-nile/issues/active/d0634/d0634.md:303 (vacuous: empty Judged section; not a criterion, derived by ./zn trace from "none") | .trackers/z-nile/issues/active/d0634/check.sh:23 (vacuous: empty Judged section has no check; cites finish) | z-nile/go/internal/gitx/darwingit.go:1 (vacuous: empty Judged section implements nothing) |
| d0634:AC8: none | .trackers/z-nile/issues/active/d0634/d0634.md:306 (vacuous: empty Observed section; not a criterion, derived by ./zn trace from "none") | .trackers/z-nile/issues/active/d0634/check.sh:23 (vacuous: empty Observed section has no check; cites finish) | z-nile/go/internal/gitx/darwingit.go:1 (vacuous: empty Observed section implements nothing) |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh | d0634:P2, d0634:S2, d0634:AC4 |
| z-nile/engine/dispatcher.luau | d0634:P2, d0634:S2, d0634:AC5 |
| z-nile/engine/light.luau | d0634:S2, d0634:AC4 |
| z-nile/engine/reap.luau | d0634:S1, d0634:AC3 |
| z-nile/go/cmd/zn/init.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/cmd/zn/install.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/cmd/zn/main.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/cmd/zn/main_test.go | d0634:P1, d0634:P2, d0634:S1, d0634:S2, d0634:AC2, d0634:AC6 |
| z-nile/go/cmd/zn/workui.go | d0634:P1, d0634:S1, d0634:AC2 |
| z-nile/go/internal/cmd/cli/env.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/closecmd/closecmd_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | d0634:S2, d0634:AC4 |
| z-nile/go/internal/cmd/dispatch/step.go | d0634:P2, d0634:S2, d0634:AC5 |
| z-nile/go/internal/cmd/fold/fold_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/guardutil/modelpreflight.go | d0634:P2, d0634:S2, d0634:AC5, d0634:AC6 |
| z-nile/go/internal/cmd/guess/guess_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/metrics/metrics_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/model/modelguard_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/newcmd/newcmd_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/provenance/provenance_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/reap/reap.go | d0634:S1, d0634:AC3 |
| z-nile/go/internal/cmd/reap/reap_test.go | d0634:S1, d0634:AC3 |
| z-nile/go/internal/cmd/recombine/recombine_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/record/record_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/release/release_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/rework/rework_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/run/run.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/spend/spend_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/spendutil/spendutil_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/stateutil/execenv.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/stateutil/liveemitter.go | d0634:P1, d0634:S1, d0634:AC1 |
| z-nile/go/internal/cmd/stateutil/liveemitter_test.go | d0634:P1, d0634:S1, d0634:AC1 |
| z-nile/go/internal/cmd/stateutil/stateutil_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/status/status_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/unfold/unfold_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/cmd/who/who_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/gittest/gittest.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/gittest/gittest_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/gitx/darwingit.go | d0634:P2, d0634:S2, d0634:AC5, d0634:AC6 |
| z-nile/go/internal/gitx/env_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/gitx/plumbing.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/host/front_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/host/host.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/host/host_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/livecmd/autostart.go | d0634:P1, d0634:S1, d0634:AC2 |
| z-nile/go/internal/livecmd/livecmd_test.go | d0634:P1, d0634:P2, d0634:S1, d0634:S2, d0634:AC2, d0634:AC6 |
| z-nile/go/internal/payload/payload.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/porttest/port_golden_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/projects/atenv_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/projects/projects.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/publish/redact_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/release/publish.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/go/internal/setup/setup_test.go | d0634:P2, d0634:S2, d0634:AC6 |
| z-nile/lib/fence.sh | d0634:P2, d0634:S2, d0634:AC4 |
| z-nile/lib/gitpath.sh | d0634:P2, d0634:S2, d0634:AC4 |
| zn | d0634:P2, d0634:S2, d0634:AC4 |
