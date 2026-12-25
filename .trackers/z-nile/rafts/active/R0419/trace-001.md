# Trace: R0419

Commit: 4ccbbce20ba8f43261315c6cc883b4d13b1539f7

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0729:P1: Reorganize open idle tickets into a fixed number of meaningful tributaries per project so rafts and backlog views stay cleanly structured |  |  |  |
| f0729:AC1: preview selects only unassigned or absent open idle backlog tickets, prints assignments, makes no writes, and prints nothing to rebalance when none qualify |  |  |  |
| f0729:AC2: selection skips active, done, retired, closed, preparing, live-raft member, already-valid, and tributary_pinned tickets |  |  |  |
| f0729:AC3: deterministic matching reads tributaries.toml read-only, fails closed on malformed/empty/missing config, applies cohort > upstream depends_on > TF-IDF cosine similarity > reverse depends_on > fallback precedence, prefers distinctive high-IDF terms over long generic purposes, and matches tributary member centroids |  |  |  |
| f0729:AC4: --apply refuses in main checkout, writes in linked worktree after previewing, edits only tributary: losslessly, is idempotent, and fails closed on malformed frontmatter before writing |  |  |  |
| f0729:AC5: --project scopes to one project and invalid flags/arguments exit non-zero while --help prints usage and exits 0 |  |  |  |
| f0729:AC6: nativeGoCommands registers rebalance-tributaries sorted and duplicate-free, wave_d1/main/render wire and document it, and TestNativeGoCommands and TestAfterTheCutoverEveryCommandIsGo pass |  |  |  |
| f0729:AC7: none |  |  |  |
| f0729:AC8: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go |  |
| z-nile/go/cmd/zn/commands_test.go |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/cmd/zn/wave_d1.go |  |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go |  |
| z-nile/go/internal/cmd/rebalance/plan.go |  |
| z-nile/go/internal/cmd/rebalance/rebalance.go |  |
| z-nile/go/internal/cmd/rebalance/rebalance_test.go |  |
| z-nile/go/internal/cmd/stateutil/render.go |  |
