# Trace: R0378

Commit: c025cf390f4398cfaf7d9116c74a04c88cb1bff1

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0717:P1: Stop live_launcher.go from injecting ZN_LIVE_DIR on test-exec and pass ZN_LIVE_DIR into gittest.Env in hotlist_test.go and hot_parity_test.go |  |  |  |
| d0717:AC1: zn live test-exec omits default ZN_LIVE_ROOT and ZN_LIVE_DIR while preserving explicit ZN_LIVE_DIR and other live ops' defaults |  |  |  |
| d0717:AC2: TestHotListFallsBackInCleanDivergedLinkedWorktree and TestCollectHotParityWithCollect pass with decoy ZN_LIVE_DIR and ZN_LIVE_ROOT set in the process environment |  |  |  |
| d0717:AC3: touched Go packages pass gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest |  |  |  |
| d0717:AC4: none |  |  |  |
| d0717:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/live_launcher.go |  |
| z-nile/go/cmd/zn/live_launcher_test.go |  |
| z-nile/go/internal/cmd/query/hotlist_test.go |  |
| z-nile/go/internal/cmd/work/hot_parity_test.go |  |
