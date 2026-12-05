# Trace: R0238

Commit: 306b376fa5708aa65f594f3651ae734b841d5ece

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0508:P1: Running [scanners.spec.luau](file:///Users/philipbergen/code/pickman/.worktree/capture-scanners-except/z-nile/tests/acceptance/c0193/scanners.spec.luau) fails because `scanners.EXCEPT` in [scanners.luau](file:///Users/philipbergen/code/pickman/.worktree/capture-scanners-except/z-nile/tests/lib/scanners.luau) is missing 7 entries for characters compared in `checkpaths.lintText` (`"!"`) and in `skills.oldLessonIds` and `skills.oldNames` (`":"`, `"?"`, `"L"`). |  |  |  |
| c0508:S1: Add the 7 missing `scanners.EXCEPT` entries with rationale strings to [scanners.luau](file:///Users/philipbergen/code/pickman/.worktree/capture-scanners-except/z-nile/tests/lib/scanners.luau) so [scanners.spec.luau](file:///Users/philipbergen/code/pickman/.worktree/capture-scanners-except/z-nile/tests/acceptance/c0193/scanners.spec.luau) passes. |  |  |  |
| c0508:AC1: `tests/acceptance/c0193/scanners.spec.luau` |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/tests/lib/scanners.luau |  |
