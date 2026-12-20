# Trace: R0378

Commit: c025cf390f4398cfaf7d9116c74a04c88cb1bff1

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0717:P1: Stop live_launcher.go from injecting ZN_LIVE_DIR on test-exec and pass ZN_LIVE_DIR into gittest.Env in hotlist_test.go and hot_parity_test.go | .trackers/z-nile/issues/active/d0717/d0717.md:68 | .trackers/z-nile/issues/active/d0717/check.sh:37 (`TestD0717AC1_TestExecOmitsDefaultLiveEnv`); .trackers/z-nile/issues/active/d0717/check.sh:38 (`TestD0717AC2_HotTestsIgnoreInheritedLiveEnv`) | z-nile/go/cmd/zn/live_launcher.go:82; z-nile/go/internal/cmd/query/hotlist_test.go:32; z-nile/go/internal/cmd/work/hot_parity_test.go:35 |
| d0717:AC1: zn live test-exec omits default ZN_LIVE_ROOT and ZN_LIVE_DIR while preserving explicit ZN_LIVE_DIR and other live ops' defaults | .trackers/z-nile/issues/active/d0717/d0717.md:70 | .trackers/z-nile/issues/active/d0717/check.sh:37 (`TestD0717AC1_TestExecOmitsDefaultLiveEnv` via `ac1_test_exec_env_test.go`, plus `TestRunLiveLauncherTestExecEnv` via `ac3`) | z-nile/go/cmd/zn/live_launcher.go:82; z-nile/go/cmd/zn/live_launcher_test.go:11 |
| d0717:AC2: TestHotListFallsBackInCleanDivergedLinkedWorktree and TestCollectHotParityWithCollect pass with decoy ZN_LIVE_DIR and ZN_LIVE_ROOT set in the process environment | .trackers/z-nile/issues/active/d0717/d0717.md:85 | .trackers/z-nile/issues/active/d0717/check.sh:38 (`TestD0717AC2_HotTestsIgnoreInheritedLiveEnv` via `ac2_hot_tests_test.go`) | z-nile/go/internal/cmd/query/hotlist_test.go:32; z-nile/go/internal/cmd/work/hot_parity_test.go:35 |
| d0717:AC3: touched Go packages pass gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest | .trackers/z-nile/issues/active/d0717/d0717.md:268 | .trackers/z-nile/issues/active/d0717/check.sh:39 (`ac3`) | z-nile/go/cmd/zn/live_launcher.go:82; z-nile/go/cmd/zn/live_launcher_test.go:11; z-nile/go/internal/cmd/query/hotlist_test.go:32; z-nile/go/internal/cmd/work/hot_parity_test.go:35 |
| d0717:AC4: none | .trackers/z-nile/issues/active/d0717/d0717.md:280 (vacuous: "none" under Judged; not a criterion, derived by zn trace) | .trackers/z-nile/issues/active/d0717/check.sh:39 (vacuous: no check tests an empty Judged list; this cell proves nothing) | z-nile/go/cmd/zn/live_launcher.go:82 (vacuous: no code implements an empty Judged list; this cell proves nothing) |
| d0717:AC5: none | .trackers/z-nile/issues/active/d0717/d0717.md:283 (vacuous: "none" under Observed; not a criterion, derived by zn trace) | .trackers/z-nile/issues/active/d0717/check.sh:39 (vacuous: no check tests an empty Observed list; this cell proves nothing) | z-nile/go/cmd/zn/live_launcher.go:82 (vacuous: no code implements an empty Observed list; this cell proves nothing) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/live_launcher.go | d0717:P1, d0717:AC1, d0717:AC3 |
| z-nile/go/cmd/zn/live_launcher_test.go | d0717:AC1, d0717:AC3 |
| z-nile/go/internal/cmd/query/hotlist_test.go | d0717:P1, d0717:AC2, d0717:AC3 |
| z-nile/go/internal/cmd/work/hot_parity_test.go | d0717:P1, d0717:AC2, d0717:AC3 |
