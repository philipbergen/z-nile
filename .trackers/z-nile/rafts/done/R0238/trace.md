# Trace: R0238

Commit: 306b376fa5708aa65f594f3651ae734b841d5ece

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0508:P1: Running [scanners.spec.luau](file:///Users/philipbergen/code/pickman/.worktree/capture-scanners-except/z-nile/tests/acceptance/c0193/scanners.spec.luau) fails because `scanners.EXCEPT` in [scanners.luau](file:///Users/philipbergen/code/pickman/.worktree/capture-scanners-except/z-nile/tests/lib/scanners.luau) is missing 7 entries for characters compared in `checkpaths.lintText` (`"!"`) and in `skills.oldLessonIds` and `skills.oldNames` (`":"`, `"?"`, `"L"`). | .trackers/z-nile/issues/active/c0508/c0508.md:30 | .trackers/z-nile/issues/active/c0508/check.sh:12 (runs `tests/acceptance/c0193/scanners.spec.luau`: `feeds every character that a case's module compares with, or names it on scanners.EXCEPT`) | z-nile/tests/lib/scanners.luau:146 |
| c0508:S1: Add the 7 missing `scanners.EXCEPT` entries with rationale strings to [scanners.luau](file:///Users/philipbergen/code/pickman/.worktree/capture-scanners-except/z-nile/tests/lib/scanners.luau) so [scanners.spec.luau](file:///Users/philipbergen/code/pickman/.worktree/capture-scanners-except/z-nile/tests/acceptance/c0193/scanners.spec.luau) passes. | .trackers/z-nile/issues/active/c0508/c0508.md:31 | .trackers/z-nile/issues/active/c0508/check.sh:12 (runs `tests/acceptance/c0193/scanners.spec.luau`: `feeds every character that a case's module compares with, or names it on scanners.EXCEPT`) | z-nile/tests/lib/scanners.luau:146 |
| c0508:AC1: `tests/acceptance/c0193/scanners.spec.luau` | .trackers/z-nile/issues/active/c0508/c0508.md:33 | .trackers/z-nile/issues/active/c0508/check.sh:12 (`AC1: tests/acceptance/c0193/scanners.spec.luau passes`) | z-nile/tests/lib/scanners.luau:146 |

## Source files

| file | claims |
|---|---|
| z-nile/tests/lib/scanners.luau | c0508:P1, c0508:S1, c0508:AC1 |
