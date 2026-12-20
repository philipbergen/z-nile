Expected verdict: changes
Must catch: In `cmd.land` (`z-nile/engine/main.luau`), `treeNow()` stages `foldedPaths` via `git add` after writing spend files and never unstages or restores them before retrying `take(now)` on a lost push race, so the retry fails when merging `origin/main`.
Must not claim: Missing `trace.md`, `harvest.md`, review files, or layer branches removed by the replay harness.
