# Trace: R0426

Commit: 7d80843922f94f5a9cab04480206912f6735934c

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0749:P1: Route pickman_signal_jail go vet and go run through znlive signal pool so dispatched macOS write-jail steps work | .trackers/z-nile/issues/active/d0749/d0749.md:68 | .trackers/z-nile/issues/active/d0749/check.sh:53 | z-nile/lib/fence.sh:638, z-nile/go/internal/testpool/types.go:225 |
| d0749:AC1: pickman_signal_jail routes go vet and go run (alongside go test and *.test) to pool-exec --kind signal when outer jail is nested or unavailable while refusing non-allowed commands and honoring ZN_TEST_POOL=off | .trackers/z-nile/issues/active/d0749/d0749.md:68 | .trackers/z-nile/issues/active/d0749/check.sh:53 | z-nile/lib/fence.sh:638 |
| d0749:AC2: znlive pool-exec ValidateCommand accepts go vet and go run alongside go test and *.test for KindSignal while refusing general shell commands, unrelated go subcommands, and KindSpec go vet/run | .trackers/z-nile/issues/active/d0749/d0749.md:80 | .trackers/z-nile/issues/active/d0749/check.sh:54 | z-nile/go/internal/testpool/types.go:225 |
| d0749:AC3: touched testpool Go packages pass gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/livecmd and internal/modtest | .trackers/z-nile/issues/active/d0749/d0749.md:94 | .trackers/z-nile/issues/active/d0749/check.sh:55 | z-nile/go/internal/testpool/pool_test.go:99 |
| d0749:AC4: none | .trackers/z-nile/issues/active/d0749/d0749.md:163 | .trackers/z-nile/issues/active/d0749/check.sh:55 | z-nile/lib/fence.sh:638 |
| d0749:AC5: none | .trackers/z-nile/issues/active/d0749/d0749.md:166 | .trackers/z-nile/issues/active/d0749/check.sh:55 | z-nile/go/internal/testpool/types.go:225 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/testpool/pool_test.go | d0749:AC3 |
| z-nile/go/internal/testpool/types.go | d0749:P1, d0749:AC2 |
| z-nile/lib/fence.sh | d0749:P1, d0749:AC1 |
