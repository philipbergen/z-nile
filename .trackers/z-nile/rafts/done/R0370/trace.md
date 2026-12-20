# Trace: R0370

Commit: 8d65577b4d2f672078ace7d6293e37ae83c9b808

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0591:P1: A `./zn watch-net` repair commit pushed to main makes an in-progress `./zn dispatch` run exit 5 with "is not tracker state", as seen on 2026-12-10 when `./zn dispatch z-run R0281` stopped at 17c5a6d6d. | .trackers/z-nile/issues/active/d0591/d0591.md:36-45 | .trackers/z-nile/issues/active/d0591/check.sh:60 | z-nile/go/internal/cmd/dispatch/gitguard.go:302-304, z-nile/go/internal/trackerstate/watchvet.go:299-476 |
| d0591:S1: `dispatcher.vetMain` accepts a commit with subject 'watch-net: extend the map for a missed failure' that changes only promoted `watch.txt` files, so an in-progress dispatched run that sees that push no longer exits 5, while any other non-tracker push to main still does. | .trackers/z-nile/issues/active/d0591/d0591.md:58-123 | .trackers/z-nile/issues/active/d0591/check.sh:59, .trackers/z-nile/issues/active/d0591/check.sh:60 | z-nile/go/internal/trackerstate/watchvet.go:299-476, z-nile/go/internal/cmd/dispatch/gitguard.go:274-339 |
| d0591:AC1: `trackerstate.VetWatchNetCommit` validates all 4 `watchcmd/net.go` commit shapes (`recordPass`, `repairAndPush`, `suiteRed`, `slowRed`) with regular modes, `watchmap.FileFor` paths (excluding `tests/acceptance/*.watch.txt` and empty stems), non-empty `watchmap.Parse`, newly added `dNNNN` defects with `status: backlog` and exact slug-paired `defect.go` `check.sh` stubs, `publish.ParseCounters` delta checks including legacy counter migration, optional `Co-authored-by:` trailers, and single-parent checks, rejecting forged variants with non-empty reasons (`acceptance/ac1_watchvet_test.go`). | .trackers/z-nile/issues/active/d0591/d0591.md:55-97 | .trackers/z-nile/issues/active/d0591/check.sh:59 | z-nile/go/internal/trackerstate/watchvet.go:167-476, z-nile/go/internal/publish/guard.go:319-360 |
| d0591:AC2: `dispatcher.vetMainResult` (and `vetMain` wrapper) accepts all 4 `watch-net` commit shapes arriving on `origin/main` during a dispatched step while `brokerPush` and the wrapper's bare `trackerstate.CheckEach` continue to refuse them (`acceptance/ac2_dispatch_vet_test.go`). | .trackers/z-nile/issues/active/d0591/d0591.md:107-116 | .trackers/z-nile/issues/active/d0591/check.sh:60 | z-nile/go/internal/cmd/dispatch/gitguard.go:274-339 |
| d0591:AC3: Transient fetch failure (`fresh == ""` after retries in `gitguard.go`) returns retryable `dispatch.OutcomeNetwork` (exit 1) without latching `dispatch.OutcomeTripwire` (exit 5), clears on the next plain chain `./zn dispatch <id>` (including after mid-step failure), and never overwrites an already-latched `OutcomeTripwire`, `OutcomePausedMain`, or `outcomeLost` (`acceptance/ac3_network_retry_test.go`). | .trackers/z-nile/issues/active/d0591/d0591.md:99-134 | .trackers/z-nile/issues/active/d0591/check.sh:61 | z-nile/go/internal/dispatch/chain.go:64-65, z-nile/go/internal/cmd/dispatch/gitguard.go:281-285, z-nile/go/internal/cmd/dispatch/cmd.go:220-259, z-nile/go/internal/cmd/dispatch/step.go:575-584 |
| d0591:AC4: Unverified external commits arriving on `origin/main` advance `d.guard.mark` across any vetted prefix first, pause new steps/merges (including mergeable PRs and `StagedGate`) with `dispatch.OutcomePausedMain` (exit 6), preserve worktrees and record spend, resume via `./zn dispatch retry <id>`, and keep dirty main checkout, untracked files in main checkout, `HEAD` moved off vetted `d.guard.mark` (including committed+pushed from main checkout and local commit while offline), changed `remote.origin.*`/`url.*`, rewritten `origin/main`, and own-target bypasses latching hard exit-5 `dispatch.OutcomeTripwire` (`acceptance/ac4_paused_main_test.go`). | .trackers/z-nile/issues/active/d0591/d0591.md:99-134 | .trackers/z-nile/issues/active/d0591/check.sh:62 | z-nile/go/internal/dispatch/chain.go:25-26, z-nile/go/internal/cmd/dispatch/gitguard.go:312-399, z-nile/go/internal/cmd/dispatch/cmd.go:277-345, z-nile/go/internal/cmd/dispatch/chain.go:208, z-nile/go/internal/cmd/dispatch/step.go:641-648 |
| d0591:AC5: Go hygiene passes (`gofmt -l`, `go vet ./...`, `go run ./cmd/sigguard .`, and `go test -count=1 ./internal/trackerstate ./internal/dispatch ./internal/cmd/dispatch`). | .trackers/z-nile/issues/active/d0591/d0591.md:213 | .trackers/z-nile/issues/active/d0591/check.sh:63 | z-nile/go/internal/trackerstate/watchvet_test.go:178-432, z-nile/go/internal/dispatch/dispatch_test.go:94-101, z-nile/go/internal/cmd/dispatch/guard_test.go:53-93, z-nile/go/internal/cmd/dispatch/guard_test.go:580-623 |
| d0591:AC6: none | .trackers/z-nile/issues/active/d0591/d0591.md:226 (vacuous; Judged section is none) | .trackers/z-nile/issues/active/d0591/check.sh:65 (vacuous; no Judged criteria) | z-nile/go/internal/trackerstate/watchvet.go:1 (vacuous; no Judged criteria) |
| d0591:AC7: none | .trackers/z-nile/issues/active/d0591/d0591.md:229 (vacuous; Observed section is none) | .trackers/z-nile/issues/active/d0591/check.sh:65 (vacuous; no Observed criteria) | z-nile/go/internal/trackerstate/watchvet.go:1 (vacuous; no Observed criteria) |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/dispatch/chain.go | d0591:AC4 |
| z-nile/go/internal/cmd/dispatch/cmd.go | d0591:AC3, d0591:AC4 |
| z-nile/go/internal/cmd/dispatch/gitguard.go | d0591:P1, d0591:S1, d0591:AC2, d0591:AC3, d0591:AC4 |
| z-nile/go/internal/cmd/dispatch/guard_test.go | d0591:AC2, d0591:AC3, d0591:AC4, d0591:AC5 |
| z-nile/go/internal/cmd/dispatch/step.go | d0591:AC3, d0591:AC4 |
| z-nile/go/internal/dispatch/chain.go | d0591:AC3, d0591:AC4 |
| z-nile/go/internal/dispatch/dispatch_test.go | d0591:AC3, d0591:AC4, d0591:AC5 |
| z-nile/go/internal/publish/guard.go | d0591:AC1, d0591:AC5 |
| z-nile/go/internal/trackerstate/watchvet.go | d0591:P1, d0591:S1, d0591:AC1 |
| z-nile/go/internal/trackerstate/watchvet_test.go | d0591:AC1, d0591:AC5 |
