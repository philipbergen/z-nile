Expected verdict: changes
Must catch: `checkpaths.lintItem` in `z-nile/engine/checkpaths.luau` falsely rejects negated shell existence checks (`test ! -f`, `test ! -e`, `[[ ! -f`, `[[ ! -e`) as missing paths, breaking `restack-guard.spec.luau` and `restack-stray.spec.luau` (and `checkpaths.luau` is missing from their watch files).
Must not claim: Missing `trace.md`, `harvest.md`, review files, or layer branches removed by the replay harness.
