# Trace: R0240

Commit: 192aa7a891408eec4914f09bda5a317cbcabb817

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0509:P1: In `cmd.land` (`z-nile/engine/main.luau`), `treeNow()` stages `foldedPaths` via `git add` after `costrow.writeFiles` and never unstages or restores them before `take(now)` on a lost-race retry, causing `take(now)` to fail when merging `origin/main` (reproduced by `tests/acceptance/c0072/land.spec.luau`). |  |  |  |
| d0509:S1: In `cmd.land` (`z-nile/engine/main.luau`), restore `planned` via `costrow.restore` and unstage `foldedPaths` via `git reset --quiet` before calling `take(now)` on a lost-race retry, then re-plan and re-write `foldedPaths` after `take(now)` succeeds so the retried push includes the automatic `spend.d/*.tsv` rows. |  |  |  |
| d0509:AC1: `tests/tooling/land-retry-spend.spec.luau` passes |  |  |  |
| d0509:AC2: None. |  |  |  |
| d0509:AC3: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/engine/main.luau |  |
