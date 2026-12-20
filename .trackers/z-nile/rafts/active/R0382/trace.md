# Trace: R0382

Commit: 490535576eda0dc6fa3e911af9c18596ae5d1f01

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0719:P1: Dispatch vetMainResult and tripwire falsely stop on legitimate concurrent re-preps, staged raft landings, and main checkout fast-forwards | .trackers/z-nile/issues/active/d0719/d0719.md:45-145 | .trackers/z-nile/issues/active/d0719/check.sh:58-61 | z-nile/go/internal/trackerstate/prep.go:93-180, z-nile/go/internal/trackerstate/raft.go:35-227, z-nile/go/internal/cmd/dispatch/gitguard.go:274-323 |
| d0719:AC1: `IsValidStagedPrep` accepts `draft -> ready` preps and legitimate single-parent staged preps/re-preps of a non-closed backlog issue (`tracker: prep <id>`, doc modified with `design` in `{"draft","reviewed","ready"}` and non-closed status on `parent` and `design: ready` + `status: prepared-*` on `sha`, only that issue's backlog folder and lessons, plain modes with `100755` only on `.sh`, no deleted doc/`check.sh`), keeps `IsValidDraftToReadyPrep` rejecting `ready -> ready`, and rejects forged variants including closed parent issues (`acceptance/ac1_reprep_test.go`). | .trackers/z-nile/issues/active/d0719/d0719.md:72-101 | .trackers/z-nile/issues/active/d0719/check.sh:58 | z-nile/go/internal/trackerstate/prep.go:15-180 |
| d0719:AC2: `IsValidStagedRaft` accepts legitimate single-parent `tracker: raft <R-id>` landings of a backlog raft matching `stagegate.Gate.Raft()` (draft `check.sh`/`acceptance/`, `check.sh` present in `afterTree`, `prepared-*` with `design: ready` members or unfold-last-members, exact `retiring` moves, `carried` shrink-only edits, member `raft:`-only edits with `became` only `""`/`raftID` and strictly append-only 4-column `provenance.md`, lessons), returns all affected other item IDs, and rejects forged variants (`acceptance/ac2_raft_test.go`). | .trackers/z-nile/issues/active/d0719/d0719.md:103-128 | .trackers/z-nile/issues/active/d0719/check.sh:59 | z-nile/go/internal/trackerstate/raft.go:35-499 |
| d0719:AC3: `dispatcher.vetMainResult` accepts concurrent staged re-preps and staged raft landings of other items while refusing the run's own target or a raft touching it, and `tripwire` returns `vetPausedMain` (leaving `d.guard.mark` unadvanced) when the main checkout fast-forwards along freshly fetched `origin/main`'s first-parent line to a vetted commit strictly ahead of the paused commit, while still returning `vetTripwire` on `after == pausedSHA`, unverified `after` strictly ahead of `pausedSHA`, and backwards `HEAD` (`acceptance/ac3_dispatch_test.go`). | .trackers/z-nile/issues/active/d0719/d0719.md:130-145 | .trackers/z-nile/issues/active/d0719/check.sh:60 | z-nile/go/internal/cmd/dispatch/gitguard.go:233-437 |
| d0719:AC4: Go hygiene passes (`gofmt -l`, `go vet ./...`, `go run ./cmd/sigguard .`, and `go test -count=1 ./internal/trackerstate ./internal/cmd/dispatch`). | .trackers/z-nile/issues/active/d0719/d0719.md:208-219 | .trackers/z-nile/issues/active/d0719/check.sh:61 | z-nile/go/internal/trackerstate/trackerstate_test.go:253-377, z-nile/go/internal/trackerstate/raft_test.go:107-290, z-nile/go/internal/cmd/dispatch/guard_test.go:625-753 |
| d0719:AC5: none | .trackers/z-nile/issues/active/d0719/d0719.md:221-222 | .trackers/z-nile/issues/active/d0719/check.sh:61 | z-nile/go/internal/cmd/dispatch/gitguard.go:274 |
| d0719:AC6: none | .trackers/z-nile/issues/active/d0719/d0719.md:224-225 | .trackers/z-nile/issues/active/d0719/check.sh:61 | z-nile/go/internal/cmd/dispatch/gitguard.go:274 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/dispatch/gitguard.go | d0719:P1, d0719:AC3, d0719:AC5, d0719:AC6 |
| z-nile/go/internal/cmd/dispatch/guard_test.go | d0719:AC3, d0719:AC4 |
| z-nile/go/internal/trackerstate/prep.go | d0719:P1, d0719:AC1 |
| z-nile/go/internal/trackerstate/raft.go | d0719:P1, d0719:AC2 |
| z-nile/go/internal/trackerstate/raft_test.go | d0719:AC2, d0719:AC4 |
| z-nile/go/internal/trackerstate/trackerstate_test.go | d0719:AC1, d0719:AC4 |
