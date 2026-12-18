# Trace: R0336

Commit: bce84538ae264d00667f8da2742631c3f0d03efa

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0617:P1: Pushing claims, status stamps, spend ledgers, and operational state directly onto `refs/heads/main` generated 1,711 of 2,024 `main` commits in 31 days, causing constant push contention and forcing CLI and web UI commands to re-parse hundreds of tracker files from disk. | .trackers/z-nile/issues/active/f0617/f0617.md:21, .trackers/z-nile/issues/active/f0617/f0617.md:39-51, .trackers/z-nile/issues/active/f0617/f0617.md:183-195 | .trackers/z-nile/issues/active/f0617/check.sh:10, .trackers/z-nile/issues/active/f0617/check.sh:13, .trackers/z-nile/issues/active/f0617/check.sh:14 (runs statebus.spec.luau, cli-status-claims.spec.luau, and cli-spend-broker.spec.luau) | z-nile/go/internal/statebus/bus.go:740, z-nile/go/internal/trackerindex/index.go:211 |
| f0617:S1: Maintain a hot, tree-SHA-invalidated in-memory index of all project items, dependencies, approvals, and claims inside `znlive` so `zn list`, `zn work next`, `zn status`, and the web app answer in under 5 ms. | .trackers/z-nile/issues/active/f0617/f0617.md:27, .trackers/z-nile/issues/active/f0617/f0617.md:183-231, .trackers/z-nile/issues/active/f0617/f0617.md:236-266 | .trackers/z-nile/issues/active/f0617/acceptance/hot-znlive.spec.luau:360 :: znlive hot index RPCs and web endpoints answer in under 5 ms with zero warm misses and sync refs/zn/state/* asynchronously off main | z-nile/go/internal/trackerindex/index.go:211, z-nile/go/internal/livecmd/busindex.go:577, z-nile/go/internal/web/units.go:191 |
| f0617:S2: Move high-churn operational telemetry (active claims, worker heartbeats, status stamps, and buffered spend rows) off `refs/heads/main` onto dedicated `refs/zn/*` git refs synchronized asynchronously without advancing `main` HEAD. | .trackers/z-nile/issues/active/f0617/f0617.md:28, .trackers/z-nile/issues/active/f0617/f0617.md:39-180, .trackers/z-nile/issues/active/f0617/f0617.md:246-254 | .trackers/z-nile/issues/active/f0617/check.sh:10, .trackers/z-nile/issues/active/f0617/check.sh:12, .trackers/z-nile/issues/active/f0617/check.sh:14 (runs statebus.spec.luau, hot-znlive.spec.luau, and cli-spend-broker.spec.luau) | z-nile/go/internal/statebus/bus.go:740, z-nile/go/internal/statebus/sync.go:23, z-nile/go/internal/livecmd/busindex.go:451 |
| f0617:AC1: `internal/statebus` implements the four `refs/zn/state/{status,claims,heartbeats,spend}` orphan-commit channels with CAS conflict detection, `base_doc_blob` supersession, per-host claim/heartbeat merging, deduplicated spend TSV merging, and fail-closed validation without ever advancing `refs/heads/main`. | .trackers/z-nile/issues/active/f0617/f0617.md:39-180, .trackers/z-nile/issues/active/f0617/f0617.md:449 | .trackers/z-nile/issues/active/f0617/check.sh:10 (runs statebus.spec.luau case "internal/statebus passes Go unit tests and pins orphan refs/zn/state/* CAS, supersession, merge, and validation without advancing main") | z-nile/go/internal/statebus/types.go:33, z-nile/go/internal/statebus/codec.go:265, z-nile/go/internal/statebus/bus.go:740, z-nile/go/internal/statebus/sync.go:23, z-nile/go/internal/statebus/validate.go:36 |
| f0617:AC2: `internal/trackerindex` maintains a hot, tree-SHA-invalidated in-memory index of all project items, dependencies, approvals, claims, and heartbeats with pure-Go loose/packed ref checks, zero-subprocess warm hits, non-tracker commit tree skips, and incremental diff invalidation. | .trackers/z-nile/issues/active/f0617/f0617.md:183-231, .trackers/z-nile/issues/active/f0617/f0617.md:450 | .trackers/z-nile/issues/active/f0617/check.sh:11 (runs trackerindex.spec.luau case "internal/trackerindex passes Go unit tests and pins zero-subprocess warm hits, non-tracker tree skips, and incremental invalidation") | z-nile/go/internal/trackerindex/refs.go:91, z-nile/go/internal/trackerindex/refs.go:284, z-nile/go/internal/trackerindex/index.go:211, z-nile/go/internal/trackerfmt/contract.go:450, z-nile/go/internal/trackerindex/query.go:47 |
| f0617:AC3: `znlive` hosts `trackerindex` and serves `index-list`, `index-status`, `index-work`, `index-snapshot`, `bus-sync`, and web endpoints (`/api/units`, `/api/themes`, `/api/approvals`, `/api/state`) from RAM in under 5 ms (p95 over >= 200 items), syncing `refs/zn/state/{claims,heartbeats,spend}` asynchronously via a bounded background goroutine without advancing `refs/heads/main`. | .trackers/z-nile/issues/active/f0617/f0617.md:234-269, .trackers/z-nile/issues/active/f0617/f0617.md:451 | .trackers/z-nile/issues/active/f0617/acceptance/hot-znlive.spec.luau:360 :: znlive hot index RPCs and web endpoints answer in under 5 ms with zero warm misses and sync refs/zn/state/* asynchronously off main | z-nile/go/internal/livecmd/serve.go:55, z-nile/go/internal/livecmd/busindex.go:451, z-nile/go/internal/wire/server.go:118, z-nile/go/internal/trackerindex/webviews.go:28, z-nile/go/internal/web/web.go:164 |
| f0617:AC4: `zn status`, `zn fold`, `zn unfold`, `zn recombine`, `zn release`, `zn new raft`, `zn close`, `zn rework`, `zn ready`, `zn start`, `zn raft-plan`, and `zn sync` write/read operational status and claim stamps (including `unblocked` metadata, `rework` `BaseDocBlob` re-anchoring, legacy `origin/main` `release` override, and multi-clone fetch) on `refs/zn/state/status` off `refs/heads/main`; `zn list`, `zn status`, and `zn work next` query `znlive`'s hot index when running and fall back cleanly when `ZN_LIVE=off`, daemon absent, `--fresh`, or in a dirty/diverged worktree. | .trackers/z-nile/issues/active/f0617/f0617.md:274-288, .trackers/z-nile/issues/active/f0617/f0617.md:452 | .trackers/z-nile/issues/active/f0617/check.sh:13 (runs cli-status-claims.spec.luau case "zn status, fold, recombine, and release write claims to refs/zn/state/status off main while list, status, and work next use the hot index with clean fallback") | z-nile/go/internal/cmd/status/status.go:99, z-nile/go/internal/cmd/stateutil/bus.go:25, z-nile/go/internal/cmd/query/list.go:407, z-nile/go/internal/cmd/work/hot.go:111, z-nile/go/internal/cmd/sync/sync.go:40 |
| f0617:AC5: `zn spend`, `zn record --flush`, `model.AutospendRow` / `land`, and `zn dispatch` (`publishMeasured`) write operational spend rows to `refs/zn/state/spend` off `refs/heads/main` (zero `spend.d/*.tsv` branch commits, zero `.worktree/zn-dispatch` checkouts); `zn metrics`, `zn who`, `SpendWriters`, `approve`, `board`, and `deliveryutil` union historical committed spend with `refs/zn/state/spend` without double-counting; `renumber` and `compact` remap `refs/zn/state/{status,spend}` with current-life scoping; and `dispatch` broker validates and pushes `refs/zn/state/*` fail-closed. | .trackers/z-nile/issues/active/f0617/f0617.md:289-301, .trackers/z-nile/issues/active/f0617/f0617.md:453 | .trackers/z-nile/issues/active/f0617/check.sh:14 (runs cli-spend-broker.spec.luau case "zn spend, record --flush, and dispatch write rows to refs/zn/state/spend off main while metrics and who union them and broker validates state refs") | z-nile/go/internal/cmd/spend/spend.go:31, z-nile/go/internal/cmd/spendutil/bus.go:75, z-nile/go/internal/cmd/dispatch/spend.go:77, z-nile/go/internal/cmd/dispatch/broker.go:73, z-nile/go/internal/statebus/bus.go:987, z-nile/go/internal/statebus/bus.go:1225 |
| f0617:AC6: Human-readable committed issue designs, acceptance specs, `approval.md`, and final binding delivery records (`Rxxxx: bind` via `zn done`) remain on `refs/heads/main`, and daemon route/approval/import guards (`TestRoutesAreTheReviewedSet`, `TestNoRouteOrMethodCanApprove`, `TestTheCoreHasNoApproveOp`, `TestNoGoSourceRecordsAnApproval`) remain green. | .trackers/z-nile/issues/active/f0617/f0617.md:24, .trackers/z-nile/issues/active/f0617/f0617.md:267, .trackers/z-nile/issues/active/f0617/f0617.md:454 | .trackers/z-nile/issues/active/f0617/check.sh:15 (runs non-goals-and-guards.spec.luau case "committed designs, acceptance specs, approvals, and done bind commits stay on main and daemon approval/route/import boundaries hold") | z-nile/go/internal/web/approvals.go:248, z-nile/go/internal/live/types.go:24, z-nile/go/internal/trackerfmt/contract.go:450 |
| f0617:AC7: All new and touched Go packages satisfy `zz-arch` Rule 2 (`gofmt`, `go vet`, stdlib-only/no-CGO, exported doc comments, `sigguard`, `TestLiveSpecsWatchEveryGoSource`), `go test ./internal/porttest` and twin-file `cmp` parity for all 9 updated `c0594` golden pairs (`golden-dispatch__*`, `golden-land__*`, `golden-work__nothing-ready`) pass, and `z-nile/skills/{zz-rules,z-design,zz-arch}/SKILL.md` document the `refs/zn/state/*` operational bus and `znlive` hot index. | .trackers/z-nile/issues/active/f0617/f0617.md:302-310, .trackers/z-nile/issues/active/f0617/f0617.md:455 | .trackers/z-nile/issues/active/f0617/check.sh:38 (runs ac7_hygiene_and_porttest and go-hygiene-and-docs.spec.luau case "z-nile/go packages pass gofmt, go vet, stdlib/no-CGO/doc-comment AST checks, sigguard, live watch coverage, and skill docs pin refs/zn/state/*") | z-nile/go/internal/porttest/testdata/port/golden-work__nothing-ready.txt:1, z-nile/tests/acceptance/c0594/golden-work__nothing-ready.txt:1 |
| f0617:AC8: none | .trackers/z-nile/issues/active/f0617/f0617.md:458 (vacuous: empty Judged section says none; not a criterion, the tool derives a claim from it) | .trackers/z-nile/issues/active/f0617/check.sh:40 (vacuous: empty Judged list has no test; finish line cited solely for mechanical trace check) | z-nile/go/internal/statebus/types.go:1 (vacuous: empty Judged list has no implementation; changed file cited solely for mechanical trace check) |
| f0617:AC9: none | .trackers/z-nile/issues/active/f0617/f0617.md:461 (vacuous: empty Observed section says none; not a criterion, the tool derives a claim from it) | .trackers/z-nile/issues/active/f0617/check.sh:40 (vacuous: empty Observed list has no test; finish line cited solely for mechanical trace check) | z-nile/go/internal/statebus/types.go:1 (vacuous: empty Observed list has no implementation; changed file cited solely for mechanical trace check) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/live_launcher.go | f0617:AC3, f0617:AC7 |
| z-nile/go/internal/cmd/approve/gather.go | f0617:AC5 |
| z-nile/go/internal/cmd/board/read.go | f0617:AC4, f0617:AC5 |
| z-nile/go/internal/cmd/closecmd/closecmd.go | f0617:AC4, f0617:AC6 |
| z-nile/go/internal/cmd/compact/compact.go | f0617:AC5 |
| z-nile/go/internal/cmd/compact/compact_test.go | f0617:AC5, f0617:AC7 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | f0617:AC4 |
| z-nile/go/internal/cmd/deliveryutil/recording.go | f0617:AC5 |
| z-nile/go/internal/cmd/dispatch/broker.go | f0617:S2, f0617:AC1, f0617:AC5 |
| z-nile/go/internal/cmd/dispatch/chain.go | f0617:AC4, f0617:AC5 |
| z-nile/go/internal/cmd/dispatch/run_test.go | f0617:AC5, f0617:AC7 |
| z-nile/go/internal/cmd/dispatch/spend.go | f0617:P1, f0617:S2, f0617:AC5 |
| z-nile/go/internal/cmd/dispatch/step.go | f0617:AC5 |
| z-nile/go/internal/cmd/fold/fold.go | f0617:P1, f0617:S2, f0617:AC4 |
| z-nile/go/internal/cmd/guardutil/sendback.go | f0617:AC2, f0617:AC4 |
| z-nile/go/internal/cmd/land/land.go | f0617:S2, f0617:AC5, f0617:AC6 |
| z-nile/go/internal/cmd/land/land_test.go | f0617:AC5, f0617:AC7 |
| z-nile/go/internal/cmd/livefacts/codemap.go | f0617:AC2, f0617:AC3 |
| z-nile/go/internal/cmd/livefacts/sections.go | f0617:AC2, f0617:AC3 |
| z-nile/go/internal/cmd/livefacts/unitsfacts.go | f0617:AC2, f0617:AC3 |
| z-nile/go/internal/cmd/metrics/metrics.go | f0617:AC5 |
| z-nile/go/internal/cmd/model/autospend.go | f0617:P1, f0617:S2, f0617:AC5 |
| z-nile/go/internal/cmd/model/model.go | f0617:AC4, f0617:AC5 |
| z-nile/go/internal/cmd/model/modelguard_test.go | f0617:AC4, f0617:AC5 |
| z-nile/go/internal/cmd/newcmd/newcmd.go | f0617:AC4, f0617:AC6 |
| z-nile/go/internal/cmd/query/approval.go | f0617:AC2, f0617:AC6 |
| z-nile/go/internal/cmd/query/guesses.go | f0617:AC2, f0617:AC6 |
| z-nile/go/internal/cmd/query/hotlist_test.go | f0617:AC4, f0617:AC7 |
| z-nile/go/internal/cmd/query/list.go | f0617:P1, f0617:S1, f0617:AC4 |
| z-nile/go/internal/cmd/query/raftplan.go | f0617:AC4 |
| z-nile/go/internal/cmd/query/rounds.go | f0617:AC2, f0617:AC4 |
| z-nile/go/internal/cmd/ready/ready.go | f0617:AC4, f0617:AC6 |
| z-nile/go/internal/cmd/recombine/recombine.go | f0617:P1, f0617:S2, f0617:AC4 |
| z-nile/go/internal/cmd/record/record.go | f0617:S2, f0617:AC5 |
| z-nile/go/internal/cmd/release/release.go | f0617:P1, f0617:S2, f0617:AC4 |
| z-nile/go/internal/cmd/renumber/renumber.go | f0617:AC5 |
| z-nile/go/internal/cmd/rework/rework.go | f0617:AC4, f0617:AC6 |
| z-nile/go/internal/cmd/spend/spend.go | f0617:P1, f0617:S2, f0617:AC5 |
| z-nile/go/internal/cmd/spend/spend_test.go | f0617:AC5, f0617:AC7 |
| z-nile/go/internal/cmd/spendutil/bus.go | f0617:S2, f0617:AC5 |
| z-nile/go/internal/cmd/spendutil/bus_test.go | f0617:AC5, f0617:AC7 |
| z-nile/go/internal/cmd/spendutil/costrow.go | f0617:AC5 |
| z-nile/go/internal/cmd/spendutil/reviewrec.go | f0617:AC5 |
| z-nile/go/internal/cmd/start/start.go | f0617:AC4 |
| z-nile/go/internal/cmd/stateutil/bus.go | f0617:S2, f0617:AC4 |
| z-nile/go/internal/cmd/stateutil/claims.go | f0617:AC4 |
| z-nile/go/internal/cmd/stateutil/idea.go | f0617:AC2, f0617:AC4 |
| z-nile/go/internal/cmd/stateutil/liveemitter.go | f0617:AC3, f0617:AC4 |
| z-nile/go/internal/cmd/stateutil/sendback.go | f0617:AC2, f0617:AC4 |
| z-nile/go/internal/cmd/status/status.go | f0617:P1, f0617:S1, f0617:S2, f0617:AC4, f0617:AC5 |
| z-nile/go/internal/cmd/status/status_test.go | f0617:AC4, f0617:AC7 |
| z-nile/go/internal/cmd/sync/sync.go | f0617:S2, f0617:AC4 |
| z-nile/go/internal/cmd/unfold/unfold.go | f0617:P1, f0617:S2, f0617:AC4 |
| z-nile/go/internal/cmd/who/who.go | f0617:AC4, f0617:AC5 |
| z-nile/go/internal/cmd/work/cmd.go | f0617:S1, f0617:AC4, f0617:AC7 |
| z-nile/go/internal/cmd/work/hot.go | f0617:P1, f0617:S1, f0617:AC4 |
| z-nile/go/internal/cmd/work/hot_parity_test.go | f0617:AC4, f0617:AC7 |
| z-nile/go/internal/cmd/work/workread.go | f0617:AC4 |
| z-nile/go/internal/live/types.go | f0617:S1, f0617:AC3, f0617:AC6 |
| z-nile/go/internal/livecmd/appd.go | f0617:AC3 |
| z-nile/go/internal/livecmd/autostart.go | f0617:AC3, f0617:AC6 |
| z-nile/go/internal/livecmd/busindex.go | f0617:S1, f0617:S2, f0617:AC3 |
| z-nile/go/internal/livecmd/busindex_test.go | f0617:AC3, f0617:AC7 |
| z-nile/go/internal/livecmd/client.go | f0617:AC3 |
| z-nile/go/internal/livecmd/livecmd.go | f0617:AC3 |
| z-nile/go/internal/livecmd/opts.go | f0617:AC3 |
| z-nile/go/internal/livecmd/pool.go | f0617:AC3 |
| z-nile/go/internal/livecmd/serve.go | f0617:S1, f0617:S2, f0617:AC3 |
| z-nile/go/internal/livecmd/term_test.go | f0617:AC3, f0617:AC7 |
| z-nile/go/internal/notify/notify.go | f0617:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-design.txt | f0617:AC4, f0617:AC5, f0617:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__conflict.txt | f0617:AC4, f0617:AC5, f0617:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__design-step.txt | f0617:AC4, f0617:AC5, f0617:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__gate-refuses.txt | f0617:AC4, f0617:AC5, f0617:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__head-moved.txt | f0617:AC4, f0617:AC5, f0617:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-land__behind.txt | f0617:AC5, f0617:AC6, f0617:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-land__capture.txt | f0617:AC5, f0617:AC6, f0617:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-land__message.txt | f0617:AC5, f0617:AC6, f0617:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-work__nothing-ready.txt | f0617:AC4, f0617:AC7 |
| z-nile/go/internal/publish/publish.go | f0617:S2, f0617:AC1, f0617:AC5 |
| z-nile/go/internal/statebus/bus.go | f0617:P1, f0617:S2, f0617:AC1, f0617:AC4, f0617:AC5 |
| z-nile/go/internal/statebus/codec.go | f0617:S2, f0617:AC1 |
| z-nile/go/internal/statebus/statebus_test.go | f0617:AC1, f0617:AC7 |
| z-nile/go/internal/statebus/sync.go | f0617:S2, f0617:AC1, f0617:AC3 |
| z-nile/go/internal/statebus/types.go | f0617:S2, f0617:AC1 |
| z-nile/go/internal/statebus/validate.go | f0617:S2, f0617:AC1, f0617:AC5 |
| z-nile/go/internal/trackerfmt/contract.go | f0617:S1, f0617:AC2, f0617:AC6 |
| z-nile/go/internal/trackerfmt/rework.go | f0617:S1, f0617:AC2, f0617:AC4 |
| z-nile/go/internal/trackerfmt/rounds.go | f0617:S1, f0617:AC2, f0617:AC4 |
| z-nile/go/internal/trackerfmt/sections.go | f0617:S1, f0617:AC2, f0617:AC3 |
| z-nile/go/internal/trackerfmt/spend.go | f0617:AC2, f0617:AC5 |
| z-nile/go/internal/trackerindex/index.go | f0617:P1, f0617:S1, f0617:AC2, f0617:AC3 |
| z-nile/go/internal/trackerindex/parity_test.go | f0617:AC2, f0617:AC3, f0617:AC7 |
| z-nile/go/internal/trackerindex/parse.go | f0617:S1, f0617:AC2, f0617:AC6 |
| z-nile/go/internal/trackerindex/query.go | f0617:S1, f0617:AC2, f0617:AC3, f0617:AC4 |
| z-nile/go/internal/trackerindex/refs.go | f0617:S1, f0617:AC2 |
| z-nile/go/internal/trackerindex/refs_test.go | f0617:AC2, f0617:AC7 |
| z-nile/go/internal/trackerindex/trackerindex_test.go | f0617:AC2, f0617:AC3, f0617:AC7 |
| z-nile/go/internal/trackerindex/types.go | f0617:S1, f0617:AC2 |
| z-nile/go/internal/trackerindex/webviews.go | f0617:S1, f0617:AC2, f0617:AC3 |
| z-nile/go/internal/web/approvals.go | f0617:S1, f0617:AC3, f0617:AC6 |
| z-nile/go/internal/web/approvals_scoped_test.go | f0617:AC3, f0617:AC6, f0617:AC7 |
| z-nile/go/internal/web/etag.go | f0617:S1, f0617:AC3 |
| z-nile/go/internal/web/page.go | f0617:AC3, f0617:AC6 |
| z-nile/go/internal/web/themes.go | f0617:S1, f0617:AC3 |
| z-nile/go/internal/web/units.go | f0617:S1, f0617:AC3 |
| z-nile/go/internal/web/web.go | f0617:S1, f0617:AC3, f0617:AC6 |
| z-nile/go/internal/where/where.go | f0617:AC3, f0617:AC7 |
| z-nile/go/internal/where/where_test.go | f0617:AC3, f0617:AC7 |
| z-nile/go/internal/wire/server.go | f0617:S1, f0617:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__chain-design.txt | f0617:AC4, f0617:AC5, f0617:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__conflict.txt | f0617:AC4, f0617:AC5, f0617:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__design-step.txt | f0617:AC4, f0617:AC5, f0617:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__gate-refuses.txt | f0617:AC4, f0617:AC5, f0617:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__head-moved.txt | f0617:AC4, f0617:AC5, f0617:AC7 |
| z-nile/tests/acceptance/c0594/golden-land__behind.txt | f0617:AC5, f0617:AC6, f0617:AC7 |
| z-nile/tests/acceptance/c0594/golden-land__capture.txt | f0617:AC5, f0617:AC6, f0617:AC7 |
| z-nile/tests/acceptance/c0594/golden-land__message.txt | f0617:AC5, f0617:AC6, f0617:AC7 |
| z-nile/tests/acceptance/c0594/golden-work__nothing-ready.txt | f0617:AC4, f0617:AC7 |
