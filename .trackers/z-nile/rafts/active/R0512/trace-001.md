# Trace: R0512

Commit: 530488ebcf52db7b4f9bd6666ad95b43a804c126

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0775:P1: Landing a non-early raft with a raft-level `acceptance/` folder leaves it unpromoted in `.trackers/<project>/rafts/done/<R-id>/acceptance/` because `PromotedItems`, `done.go`, and `bindvet.go` only handle member `acceptance/` folders, causing `./zn audit` to fail with `ERROR spec-not-promoted` (as seen on `R0371` at `7cf625289`). |  |  |  |
| d0775:S1: Update `PromotedItems`, `done.go` (promotion, `hasPromotedSpecs`, rollback), and `bindvet.go` (`JudgeBindDelta`) so non-early raft landings promote raft-level `acceptance/` specs to `<raftHome>/tests/acceptance/<R-id>/` alongside member specs, and promote `R0371`'s existing `acceptance/` folder into `z-nile/tests/acceptance/R0371/` so `./zn audit` passes for `R0371`. |  |  |  |
| d0775:AC1: PromotedItems includes the raft itself, promote-check includes raft acceptance on non-early/final runs, omits it on early/partial runs, and disables proof-cache read/write when omitted |  |  |  |
| d0775:AC2: non-early done promotes raft acceptance, synthesizes watch.txt for raft specs, runs raft specs, rolls back newly created empty dirs across member and raft, skips on early landing, and gates proof-cache reuse |  |  |  |
| d0775:AC3: VetBindCommit accepts valid raft acceptance promotion (including cross-project and valid synthesized watch.txt) and rejects tampered, dropped, duplicated-in-done, extra, wrong-home, active-leftover, or invalid synthesized watch.txt cases |  |  |  |
| d0775:AC4: R0371 acceptance is promoted to z-nile/tests/acceptance/R0371 with watch.txt passing watch-check and completed audit with zero R0371 errors |  |  |  |
| d0775:AC5: Go formatting, vet, sigguard, and affected package tests pass with no .luau files in acceptance/ |  |  |  |
| d0775:AC6: none |  |  |  |
| d0775:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/check/promotecheck.go |  |
| z-nile/go/internal/cmd/deliveryutil/donetree.go |  |
| z-nile/go/internal/cmd/deliveryutil/donetree_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/promoted.go |  |
| z-nile/go/internal/cmd/deliveryutil/recording.go |  |
| z-nile/go/internal/cmd/done/done.go |  |
| z-nile/go/internal/cmd/query/acceptance.go |  |
| z-nile/go/internal/cmd/query/acceptance_test.go |  |
| z-nile/go/internal/proofcache/donevalidate.go |  |
| z-nile/go/internal/proofcache/tree_test.go |  |
| z-nile/go/internal/trackerstate/bindvet.go |  |
| z-nile/go/internal/trackerstate/bindvet_test.go |  |
| z-nile/go/internal/watchmap/capture.go |  |
| z-nile/go/internal/watchmap/capture_test.go |  |
