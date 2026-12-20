# Trace: R0383

Commit: 1d5c9d80311ba64e31c2f9753f723b8609d9bb6a

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0722:P1: Hot index tests fail inside macOS spec jail in linked worktrees when ZN_LIVE_SOCKDIR exceeds 100-byte Unix socket limit and falls back to /tmp | .trackers/z-nile/issues/active/d0722/d0722.md:53 | .trackers/z-nile/issues/active/d0722/check.sh:37 | z-nile/go/internal/cmd/query/hotlist_test.go:22, z-nile/go/internal/cmd/work/hot_parity_test.go:25 |
| d0722:AC1: TestHotListFallsBackInCleanDivergedLinkedWorktree and TestCollectHotParityWithCollect pass with an 85-byte TMPDIR inside a macOS spec-style jail with ZN_LIVE_SOCKDIR set and unset and leave no leaked sockets | .trackers/z-nile/issues/active/d0722/d0722.md:53 | .trackers/z-nile/issues/active/d0722/check.sh:37 | z-nile/go/internal/cmd/query/hotlist_test.go:22, z-nile/go/internal/cmd/work/hot_parity_test.go:25 |
| d0722:AC2: touched Go packages pass gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest | .trackers/z-nile/issues/active/d0722/d0722.md:220 | .trackers/z-nile/issues/active/d0722/check.sh:38 | z-nile/go/internal/cmd/query/hotlist_test.go:22, z-nile/go/internal/cmd/work/hot_parity_test.go:25 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/query/hotlist_test.go | d0722:P1, d0722:AC1, d0722:AC2 |
| z-nile/go/internal/cmd/work/hot_parity_test.go | d0722:P1, d0722:AC1, d0722:AC2 |
