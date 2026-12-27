# Trace: R0512

Commit: 530488ebcf52db7b4f9bd6666ad95b43a804c126

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0775:P1: Landing a non-early raft with a raft-level `acceptance/` folder leaves it unpromoted in `.trackers/<project>/rafts/done/<R-id>/acceptance/` because `PromotedItems`, `done.go`, and `bindvet.go` only handle member `acceptance/` folders, causing `./zn audit` to fail with `ERROR spec-not-promoted` (as seen on `R0371` at `7cf625289`). | .trackers/z-nile/issues/active/d0775/d0775.md:38 | .trackers/z-nile/issues/active/d0775/check.sh:90 | z-nile/go/internal/cmd/done/done.go:1074 |
| d0775:S1: Update `PromotedItems`, `done.go` (promotion, `hasPromotedSpecs`, rollback), and `bindvet.go` (`JudgeBindDelta`) so non-early raft landings promote raft-level `acceptance/` specs to `<raftHome>/tests/acceptance/<R-id>/` alongside member specs, and promote `R0371`'s existing `acceptance/` folder into `z-nile/tests/acceptance/R0371/` so `./zn audit` passes for `R0371`. | .trackers/z-nile/issues/active/d0775/d0775.md:72 | .trackers/z-nile/issues/active/d0775/check.sh:89 | z-nile/go/internal/cmd/deliveryutil/promoted.go:34 |
| d0775:AC1: PromotedItems includes the raft itself, promote-check includes raft acceptance on non-early/final runs, omits it on early/partial runs, and disables proof-cache read/write when omitted | .trackers/z-nile/issues/active/d0775/d0775.md:73 | .trackers/z-nile/issues/active/d0775/check.sh:89 | z-nile/go/internal/cmd/deliveryutil/promoted.go:34, z-nile/go/internal/cmd/check/promotecheck.go:82 |
| d0775:AC2: non-early done promotes raft acceptance, synthesizes watch.txt for raft specs, runs raft specs, rolls back newly created empty dirs across member and raft, skips on early landing, and gates proof-cache reuse | .trackers/z-nile/issues/active/d0775/d0775.md:82 | .trackers/z-nile/issues/active/d0775/check.sh:90 | z-nile/go/internal/cmd/done/done.go:1074, z-nile/go/internal/watchmap/capture.go:210, z-nile/go/internal/proofcache/donevalidate.go:245, z-nile/go/internal/cmd/deliveryutil/donetree.go:317 |
| d0775:AC3: VetBindCommit accepts valid raft acceptance promotion (including cross-project and valid synthesized watch.txt) and rejects tampered, dropped, duplicated-in-done, extra, wrong-home, active-leftover, or invalid synthesized watch.txt cases | .trackers/z-nile/issues/active/d0775/d0775.md:88 | .trackers/z-nile/issues/active/d0775/check.sh:91 | z-nile/go/internal/trackerstate/bindvet.go:201 |
| d0775:AC4: R0371 acceptance is promoted to z-nile/tests/acceptance/R0371 with watch.txt passing watch-check and completed audit with zero R0371 errors | .trackers/z-nile/issues/active/d0775/d0775.md:99 | .trackers/z-nile/issues/active/d0775/check.sh:92 | z-nile/go/internal/cmd/query/acceptance.go:155 |
| d0775:AC5: Go formatting, vet, sigguard, and affected package tests pass with no .luau files in acceptance/ | .trackers/z-nile/issues/active/d0775/d0775.md:174 | .trackers/z-nile/issues/active/d0775/check.sh:93 | z-nile/go/internal/cmd/deliveryutil/promoted.go:34 |
| d0775:AC6: none | .trackers/z-nile/issues/active/d0775/d0775.md:185 | .trackers/z-nile/issues/active/d0775/check.sh:89 | z-nile/go/internal/cmd/done/done.go:1074 |
| d0775:AC7: none | .trackers/z-nile/issues/active/d0775/d0775.md:188 | .trackers/z-nile/issues/active/d0775/check.sh:89 | z-nile/go/internal/cmd/done/done.go:1074 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/check/promotecheck.go | d0775:P1, d0775:S1, d0775:AC1, d0775:AC5 |
| z-nile/go/internal/cmd/deliveryutil/donetree.go | d0775:S1, d0775:AC2, d0775:AC5 |
| z-nile/go/internal/cmd/deliveryutil/donetree_test.go | d0775:AC2, d0775:AC5 |
| z-nile/go/internal/cmd/deliveryutil/promoted.go | d0775:P1, d0775:S1, d0775:AC1, d0775:AC5 |
| z-nile/go/internal/cmd/deliveryutil/recording.go | d0775:S1, d0775:AC2, d0775:AC5 |
| z-nile/go/internal/cmd/done/done.go | d0775:P1, d0775:S1, d0775:AC2, d0775:AC5 |
| z-nile/go/internal/cmd/query/acceptance.go | d0775:P1, d0775:S1, d0775:AC4, d0775:AC5 |
| z-nile/go/internal/cmd/query/acceptance_test.go | d0775:AC4, d0775:AC5 |
| z-nile/go/internal/proofcache/donevalidate.go | d0775:S1, d0775:AC2, d0775:AC5 |
| z-nile/go/internal/proofcache/tree_test.go | d0775:AC2, d0775:AC5 |
| z-nile/go/internal/trackerstate/bindvet.go | d0775:P1, d0775:S1, d0775:AC3, d0775:AC5 |
| z-nile/go/internal/trackerstate/bindvet_test.go | d0775:AC3, d0775:AC5 |
| z-nile/go/internal/watchmap/capture.go | d0775:S1, d0775:AC2, d0775:AC5 |
| z-nile/go/internal/watchmap/capture_test.go | d0775:AC2, d0775:AC5 |
