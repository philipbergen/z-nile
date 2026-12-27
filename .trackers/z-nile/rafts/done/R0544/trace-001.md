# Trace: R0544

Commit: bcb03b61b0690d3ca08239d8b72be0d303f9c130

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0135:P1: `new issue` lets you create a second backlog issue with the same slug as an existing one of the same kind; c0133 duplicated c0132 this way. | .trackers/z-nile/issues/active/c0135/c0135.md:62 | .trackers/z-nile/issues/active/c0135/check.sh:85 | z-nile/go/internal/cmd/newcmd/newcmd.go:446 |
| c0135:P2: This is tracker tooling (the z-nile project, not the game). On 2026-10-22, c0133 was captured 10 seconds after c0132, with the same title and slug `sweeper-killed-under-load` and the Problem `x`. Nothing stopped it. R0043's promoted spec (c0114's `classified.spec.luau`) requires that slugs are unique within a kind, so the duplicate had to be withdrawn by hand (user decision 2026-10-23) before R0043 could land. | .trackers/z-nile/issues/active/c0135/c0135.md:54 | .trackers/z-nile/issues/active/c0135/check.sh:85 | z-nile/go/internal/trackerfmt/slugs.go:26 |
| c0135:P3: **Outcome:** `new issue` refuses a slug that another item of the same kind already uses, and creates nothing. | .trackers/z-nile/issues/active/c0135/c0135.md:62 | .trackers/z-nile/issues/active/c0135/check.sh:85 | z-nile/go/internal/cmd/newcmd/newcmd.go:200 |
| c0135:S1: Before allocating an id, look up every item of the same kind (issues or rafts) in every lifecycle folder, and refuse when one already has the slug. The error names that item's id. | .trackers/z-nile/issues/active/c0135/c0135.md:101 | .trackers/z-nile/issues/active/c0135/check.sh:85 | z-nile/go/internal/cmd/newcmd/newcmd.go:100 |
| c0135:AC1: `new issue` refuses a slug another issue uses in any root or state (backlog, `active/`, `done/`, closed won't do; local or `origin/main` including emergent `--raft` and padded `slug:`), names the owner ID and path, prints no `PICKMAN_PUBLISH` hint, writes and publishes nothing, and allows a slug used only by a raft. | .trackers/z-nile/issues/active/c0135/c0135.md:62 | .trackers/z-nile/issues/active/c0135/check.sh:85 | z-nile/go/internal/cmd/newcmd/newcmd.go:446 |
| c0135:AC2: `new raft` refuses a slug another live or retired raft uses (local or `origin/main`, publish or offline) and allows issue-only slugs; `raft-plan` gives each planned raft a free suffixed slug (ignoring issue slugs); and `zn ready <issue>` gives a single raft a free suffixed slug when the bare slug is taken. | .trackers/z-nile/issues/active/c0135/c0135.md:63 | .trackers/z-nile/issues/active/c0135/check.sh:87 | z-nile/go/internal/cmd/newcmd/newcmd.go:765 |
| c0135:AC3: `./zn audit` reports each distinct-ID slug clash once as `error slug-duplicate <path>: <kind> <slug>: <ids> (<hint>)` with kind-specific hints (never for issue-vs-raft or two copies of one ID), `./zn list` still prints items on a clashed tree, and `./zn compact` refuses it. | .trackers/z-nile/issues/active/c0135/c0135.md:65 | .trackers/z-nile/issues/active/c0135/check.sh:89 | z-nile/go/internal/cmd/audit/audit.go:465 |
| c0135:AC4: `watch-net` allocates free suffixed slugs (`<base>`, `<base>-2`, ...) for all three automated slugs (`slow-tier-red`, `suite-red`, `watch-map-miss`) ignoring non-issue items, and deduplicates open `<base>` or `<base>-<n>` (`n >= 2`) items. | .trackers/z-nile/issues/active/c0135/c0135.md:71 | .trackers/z-nile/issues/active/c0135/check.sh:91 | z-nile/go/internal/cmd/watchcmd/defect.go:268 |
| c0135:AC5: `trackerstate.VetWatchNetCommit` accepts exact `<base>` and `<base>-<n>` (`n >= 2`) and rejects `<base>-0`, `<base>-1`, `<base>-02`, and non-numeric suffixes for all three automated `watch-net` slugs. | .trackers/z-nile/issues/active/c0135/c0135.md:72 | .trackers/z-nile/issues/active/c0135/check.sh:93 | z-nile/go/internal/trackerstate/watchvet.go:244 |
| c0135:AC6: `z-nile/skills/zz-rules/SKILL.md` documents the slug-uniqueness rule (`slug-duplicate`, retired rafts, issue-vs-raft separation, two copies of one ID) and `z-nile/skills/z-idea/SKILL.md` documents what to do when `new issue` refuses a taken slug. | .trackers/z-nile/issues/active/c0135/c0135.md:115 | .trackers/z-nile/issues/active/c0135/check.sh:95 | z-nile/go/internal/cmd/audit/audit.go:465 |
| c0135:AC7: the real tracker audits with zero `slug-duplicate` errors and the overridden `z-nile/tests/acceptance/c0082/cli.spec.luau` passes. | .trackers/z-nile/issues/active/c0135/c0135.md:123 | .trackers/z-nile/issues/active/c0135/check.sh:97 | z-nile/go/internal/cmd/audit/audit.go:465 |
| c0135:AC8: `c0135/acceptance/` contains no `.luau` files, `internal/trackerfmt` stays pure (no `internal/cmd/` or `os/exec` imports), and touched Go packages plus `internal/modtest` pass `gofmt -l`, `go vet`, and `go test` under `pickman_signal_jail`. | .trackers/z-nile/issues/active/c0135/c0135.md:75 | .trackers/z-nile/issues/active/c0135/check.sh:99 | z-nile/go/internal/trackerfmt/slugs.go:1 |
| c0135:AC9: None. | .trackers/z-nile/issues/active/c0135/c0135.md:221 | .trackers/z-nile/issues/active/c0135/check.sh:99 | z-nile/go/internal/trackerfmt/slugs.go:1 |
| c0135:AC10: None. | .trackers/z-nile/issues/active/c0135/c0135.md:224 | .trackers/z-nile/issues/active/c0135/check.sh:99 | z-nile/go/internal/trackerfmt/slugs.go:1 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/audit/audit.go | c0135:AC3, c0135:AC7 |
| z-nile/go/internal/cmd/audit/audit_test.go | c0135:AC3, c0135:AC8 |
| z-nile/go/internal/cmd/newcmd/newcmd.go | c0135:P1, c0135:P2, c0135:P3, c0135:S1, c0135:AC1, c0135:AC2 |
| z-nile/go/internal/cmd/newcmd/newcmd_test.go | c0135:AC1, c0135:AC8 |
| z-nile/go/internal/cmd/query/cluster.go | c0135:AC2 |
| z-nile/go/internal/cmd/query/cluster_test.go | c0135:AC2, c0135:AC8 |
| z-nile/go/internal/cmd/query/raftplan.go | c0135:AC2 |
| z-nile/go/internal/cmd/ready/ready.go | c0135:AC2 |
| z-nile/go/internal/cmd/ready/ready_test.go | c0135:AC2, c0135:AC8 |
| z-nile/go/internal/cmd/remap/remap_test.go | c0135:AC3, c0135:AC8 |
| z-nile/go/internal/cmd/stateutil/render.go | c0135:AC1, c0135:AC2 |
| z-nile/go/internal/cmd/watchcmd/defect.go | c0135:AC4 |
| z-nile/go/internal/cmd/watchcmd/watchcmd_test.go | c0135:AC4, c0135:AC8 |
| z-nile/go/internal/cmd/work/c0135_slugs_test.go | c0135:AC2, c0135:AC8 |
| z-nile/go/internal/cmd/work/f0420_test.go | c0135:AC8 |
| z-nile/go/internal/cmd/work/hot.go | c0135:AC2 |
| z-nile/go/internal/cmd/work/hot_parity_test.go | c0135:AC2, c0135:AC8 |
| z-nile/go/internal/cmd/work/plan_test.go | c0135:AC2, c0135:AC8 |
| z-nile/go/internal/cmd/work/work.go | c0135:AC2 |
| z-nile/go/internal/cmd/work/workpick.go | c0135:AC2 |
| z-nile/go/internal/cmd/work/workread.go | c0135:AC2 |
| z-nile/go/internal/livecmd/busindex.go | c0135:AC2 |
| z-nile/go/internal/trackerfmt/slugs.go | c0135:P2, c0135:S1, c0135:AC1, c0135:AC2, c0135:AC3, c0135:AC4, c0135:AC5, c0135:AC8 |
| z-nile/go/internal/trackerfmt/slugs_test.go | c0135:AC8 |
| z-nile/go/internal/trackerindex/c0135_slugs_test.go | c0135:AC2, c0135:AC8 |
| z-nile/go/internal/trackerindex/query.go | c0135:AC2 |
| z-nile/go/internal/trackerindex/types.go | c0135:AC2 |
| z-nile/go/internal/trackerstate/watchvet.go | c0135:AC5 |
| z-nile/go/internal/trackerstate/watchvet_test.go | c0135:AC5, c0135:AC8 |
