# Trace: R0447

Commit: a0e287f392ed0fd92aa38b146f4ea208f39bb7ed

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0761:P1: zn done exports ZN_BIND_MEMBERS into raft check.sh without scrubbing it from Go tests, breaking TestBasicQueryCommands on any raft affecting query | .trackers/z-nile/issues/active/d0761/d0761.md:34 | .trackers/z-nile/issues/active/d0761/check.sh:57 | z-nile/lib/fence.sh:500 |
| d0761:AC1: pickman_signal_jail scrubs ambient ZN_BIND_MEMBERS and ZN_BIND_EARLY across all execution paths while preserving explicit overrides and argv contracts | .trackers/z-nile/issues/active/d0761/d0761.md:63 | .trackers/z-nile/issues/active/d0761/check.sh:54 | z-nile/lib/fence.sh:500 |
| d0761:AC2: sanitizeSignalEnv strips ambient ZN_BIND_MEMBERS and ZN_BIND_EARLY from KindSignal pool-exec workers while preserving TMPDIR, GOTMPDIR, and unrelated caller variables | .trackers/z-nile/issues/active/d0761/d0761.md:71 | .trackers/z-nile/issues/active/d0761/check.sh:55 | z-nile/go/internal/testpool/types.go:513 |
| d0761:AC3: go_test_guarded in z-nile/check.sh scrubs ambient ZN_BIND_MEMBERS and ZN_BIND_EARLY before invoking pickman_signal_jail -- go test while preserving that literal contract | .trackers/z-nile/issues/active/d0761/d0761.md:79 | .trackers/z-nile/issues/active/d0761/check.sh:56 | z-nile/check.sh:703 |
| d0761:AC4: execQueryQ isolates query tests so TestBasicQueryCommands passes under ambient ZN_BIND_MEMBERS and ZN_BIND_EARLY without pickman_signal_jail, and touched Go packages pass gofmt, go vet, sigguard, and go test -count=1 | .trackers/z-nile/issues/active/d0761/d0761.md:86 | .trackers/z-nile/issues/active/d0761/check.sh:57 | z-nile/go/internal/cmd/query/query_test.go:42 |
| d0761:AC5: none | .trackers/z-nile/issues/active/d0761/d0761.md:172 | .trackers/z-nile/issues/active/d0761/check.sh:54 | z-nile/lib/fence.sh:500 |
| d0761:AC6: none | .trackers/z-nile/issues/active/d0761/d0761.md:175 | .trackers/z-nile/issues/active/d0761/check.sh:54 | z-nile/lib/fence.sh:500 |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh | d0761:P1, d0761:AC3 |
| z-nile/go/internal/cmd/query/query_test.go | d0761:P1, d0761:AC4 |
| z-nile/go/internal/testpool/pool_review_test.go | d0761:AC2 |
| z-nile/go/internal/testpool/types.go | d0761:P1, d0761:AC2 |
| z-nile/lib/fence.sh | d0761:P1, d0761:AC1 |
