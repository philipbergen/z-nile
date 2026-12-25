# Trace: R0419

Commit: 4ccbbce20ba8f43261315c6cc883b4d13b1539f7

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0729:P1: Reorganize open idle tickets into a fixed number of meaningful tributaries per project so rafts and backlog views stay cleanly structured | .trackers/z-nile/issues/active/f0729/f0729.md:38 | .trackers/z-nile/issues/active/f0729/check.sh:69 | z-nile/go/internal/cmd/rebalance/plan.go:172 |
| f0729:AC1: preview selects only unassigned or absent open idle backlog tickets, prints assignments, makes no writes, and prints nothing to rebalance when none qualify | .trackers/z-nile/issues/active/f0729/f0729.md:76 | .trackers/z-nile/issues/active/f0729/check.sh:67 | z-nile/go/internal/cmd/rebalance/rebalance.go:146 |
| f0729:AC2: selection skips active, done, retired, closed, preparing, live-raft member, already-valid, and tributary_pinned tickets | .trackers/z-nile/issues/active/f0729/f0729.md:76 | .trackers/z-nile/issues/active/f0729/check.sh:68 | z-nile/go/internal/cmd/rebalance/plan.go:154 |
| f0729:AC3: deterministic matching reads tributaries.toml read-only, fails closed on malformed/empty/missing config, applies cohort > upstream depends_on > TF-IDF cosine similarity > reverse depends_on > fallback precedence, prefers distinctive high-IDF terms over long generic purposes, and matches tributary member centroids | .trackers/z-nile/issues/active/f0729/f0729.md:80 | .trackers/z-nile/issues/active/f0729/check.sh:69 | z-nile/go/internal/cmd/rebalance/plan.go:318 |
| f0729:AC4: --apply refuses in main checkout, writes in linked worktree after previewing, edits only tributary: losslessly, is idempotent, and fails closed on malformed frontmatter before writing | .trackers/z-nile/issues/active/f0729/f0729.md:94 | .trackers/z-nile/issues/active/f0729/check.sh:70 | z-nile/go/internal/cmd/rebalance/rebalance.go:159 |
| f0729:AC5: --project scopes to one project and invalid flags/arguments exit non-zero while --help prints usage and exits 0 | .trackers/z-nile/issues/active/f0729/f0729.md:96 | .trackers/z-nile/issues/active/f0729/check.sh:71 | z-nile/go/internal/cmd/rebalance/rebalance.go:35 |
| f0729:AC6: nativeGoCommands registers rebalance-tributaries sorted and duplicate-free, wave_d1/main/render wire and document it, and TestNativeGoCommands and TestAfterTheCutoverEveryCommandIsGo pass | .trackers/z-nile/issues/active/f0729/f0729.md:41 | .trackers/z-nile/issues/active/f0729/check.sh:72 | z-nile/go/cmd/zn/commands.go:62 |
| f0729:AC7: none | .trackers/z-nile/issues/active/f0729/f0729.md:201 | .trackers/z-nile/issues/active/f0729/check.sh:74 | z-nile/go/internal/cmd/rebalance/plan.go:1 |
| f0729:AC8: none | .trackers/z-nile/issues/active/f0729/f0729.md:204 | .trackers/z-nile/issues/active/f0729/check.sh:74 | z-nile/go/internal/cmd/rebalance/plan.go:1 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | f0729:AC6 |
| z-nile/go/cmd/zn/commands_test.go | f0729:AC6 |
| z-nile/go/cmd/zn/main.go | f0729:AC6 |
| z-nile/go/cmd/zn/wave_d1.go | f0729:AC6 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | f0729:AC6 |
| z-nile/go/internal/cmd/rebalance/plan.go | f0729:P1, f0729:AC1, f0729:AC2, f0729:AC3 |
| z-nile/go/internal/cmd/rebalance/rebalance.go | f0729:P1, f0729:AC1, f0729:AC2, f0729:AC3, f0729:AC4, f0729:AC5 |
| z-nile/go/internal/cmd/rebalance/rebalance_test.go | f0729:AC1, f0729:AC2, f0729:AC3, f0729:AC4, f0729:AC5 |
| z-nile/go/internal/cmd/stateutil/render.go | f0729:AC6 |
