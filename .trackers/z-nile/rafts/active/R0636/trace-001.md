# Trace: R0636

Commit: c9b3c7769f8af1144291f3c5225b41c05b4e9dc9

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0875:P1: Full-screen Stats view unifying all collected metrics, escapes, trust streaks, and an automated SDLC Bottleneck Finder | .trackers/z-nile/issues/active/f0875/f0875.md:23-35 | .trackers/z-nile/issues/active/f0875/check.sh:42 | z-nile/go/internal/stats/types.go:180-285, z-nile/go/internal/stats/bottlenecks.go:53-65, z-nile/go/internal/cmd/stats/collect.go:271-284, z-nile/go/internal/livecmd/busindex.go:459-488 |
| f0875:AC1: Pure Go `stats.AnalyzeBottlenecks` ranks all five deterministic bottleneck categories with exact thresholds, tie-breakers, `list price` labels, raft exclusion, and `#/inbox` vs `#/ticket/<id>` target routes. | .trackers/z-nile/issues/active/f0875/f0875.md:63-69 | .trackers/z-nile/issues/active/f0875/check.sh:42 | z-nile/go/internal/stats/bottlenecks.go:11-565 |
| f0875:AC2: `cmdstats.Collect` and `RefreshFacts` unify escapes, trust streaks, post-merge outcomes, `leadtime` bucket decomposition, and bottlenecks into `stats.json` (version 1) while preserving `RaftRefusal` and leaving `stats-views.json` unchanged. | .trackers/z-nile/issues/active/f0875/f0875.md:73-80 | .trackers/z-nile/issues/active/f0875/check.sh:44 | z-nile/go/internal/stats/types.go:180-285, z-nile/go/internal/cmd/stats/collect.go:271-474 |
| f0875:AC3: `znlive` refreshes `stats.json` when `refs/remotes/<remote>/main` advances without manual `zn stats --refresh`, and does not redundantly refresh when `mainSHA` is unchanged. | .trackers/z-nile/issues/active/f0875/f0875.md:81-90 | .trackers/z-nile/issues/active/f0875/check.sh:46 | z-nile/go/cmd/zn/main.go:931-937, z-nile/go/internal/livecmd/livecmd.go:33, z-nile/go/internal/livecmd/serve.go:223-224, z-nile/go/internal/livecmd/busindex.go:459-488 |
| f0875:AC4: Touched Go packages are `gofmt`-clean and `go vet`-clean, `internal/stats/bottlenecks.go` stays pure with documented exports, `internal/livecmd` imports no `internal/cmd/*`, `internal/dispatch/times.go` breaks the `leadfacts` cycle, and `acceptance/` contains no `.luau` files. | .trackers/z-nile/issues/active/f0875/f0875.md:44-85 | .trackers/z-nile/issues/active/f0875/check.sh:48 | z-nile/go/internal/dispatch/times.go:1-95, z-nile/go/internal/cmd/dispatch/times.go:1-41, z-nile/go/internal/cmd/leadfacts/leadfacts.go:21, z-nile/go/internal/stats/bottlenecks.go:1-565 |
| f0875:AC5: none | .trackers/z-nile/issues/active/f0875/f0875.md:188-189 | .trackers/z-nile/issues/active/f0875/check.sh:42 | z-nile/go/internal/stats/bottlenecks.go:53 |
| f0875:AC6: none | .trackers/z-nile/issues/active/f0875/f0875.md:191-192 | .trackers/z-nile/issues/active/f0875/check.sh:42 | z-nile/go/internal/stats/bottlenecks.go:53 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go | f0875:P1, f0875:AC3 |
| z-nile/go/internal/cmd/dispatch/times.go | f0875:AC2, f0875:AC4 |
| z-nile/go/internal/cmd/leadfacts/leadfacts.go | f0875:AC2, f0875:AC4 |
| z-nile/go/internal/cmd/stats/collect.go | f0875:P1, f0875:AC2 |
| z-nile/go/internal/cmd/stats/stats_test.go | f0875:AC2 |
| z-nile/go/internal/dispatch/times.go | f0875:AC2, f0875:AC4 |
| z-nile/go/internal/livecmd/busindex.go | f0875:P1, f0875:AC3 |
| z-nile/go/internal/livecmd/busindex_test.go | f0875:AC3 |
| z-nile/go/internal/livecmd/livecmd.go | f0875:AC3, f0875:AC4 |
| z-nile/go/internal/livecmd/serve.go | f0875:AC3 |
| z-nile/go/internal/stats/bottlenecks.go | f0875:P1, f0875:AC1, f0875:AC4 |
| z-nile/go/internal/stats/bottlenecks_test.go | f0875:AC1 |
| z-nile/go/internal/stats/types.go | f0875:P1, f0875:AC1, f0875:AC2 |
