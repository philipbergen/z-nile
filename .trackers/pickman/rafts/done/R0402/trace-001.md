# Trace: R0402

Commit: 3d5554201b48042a19947ea89974598e30e9d7d2

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0342:P1: After f0147 is done, `pickman/tests/acceptance/f0125/speeds.spec.luau` still reads the config's ramp and `Levels.ghostRate` through `:: any`, still has the fallback `levels.ghostRate or levels.ghostSpeed`, and still wraps the ramp-top bound case in `if (Session.GAME_CONFIG :: any).ramp then`. | .trackers/pickman/issues/active/c0342/c0342.md:46-50 | .trackers/pickman/issues/active/c0342/check.sh:9 | none |
| c0342:P2: Its case "the player's speed in the shipped config stays within one tile a tick on every level, frightened or not" loops to `Levels.COUNT + 1` (22 levels) while the other loops follow `levelsOf(Session.GAME_CONFIG)` (34), so its title is untrue for levels 23 to 34. | .trackers/pickman/issues/active/c0342/c0342.md:48 | .trackers/pickman/issues/active/c0342/check.sh:9 | none |
| c0342:S1: `speeds.spec.luau` contains no `:: any` read of the ramp or of `Levels.ghostRate`, no `levels.ghostRate or levels.ghostSpeed`, and no `if (Session.GAME_CONFIG :: any).ramp then`; the ramp-top bound case runs unconditionally. | .trackers/pickman/issues/active/c0342/c0342.md:46-50 | .trackers/pickman/issues/active/c0342/check.sh:9 | none |
| c0342:S2: The player case loops to `levelsOf(Session.GAME_CONFIG) + 1`, and every other case keeps its assertions unchanged or stricter. | .trackers/pickman/issues/active/c0342/c0342.md:48 | .trackers/pickman/issues/active/c0342/check.sh:9 | none |
| c0342:S3: In the same change, c0177's `pickman/tests/acceptance/c0177/narrowed.spec.luau` moves its whole-file digest to the new text, and each of its text counts that the cleanup changes is updated to the new text's true count: the guard count at line 76 goes from 1 to 0, and the `set.tuning, ramp)` count at line 71 is restated against whatever spelling the cleaned file uses. | .trackers/pickman/issues/active/c0342/c0342.md:51-55 | .trackers/pickman/issues/active/c0342/check.sh:11 | none |
| c0342:S4: The issue's Regression guard lists both `pickman/tests/acceptance/f0125/speeds.spec.luau` and `pickman/tests/acceptance/c0177/narrowed.spec.luau` as Overrides, and both specs pass after the change. | .trackers/pickman/issues/active/c0342/c0342.md:93-95 | .trackers/pickman/issues/active/c0342/check.sh:10 | none |
| c0342:AC1: `speeds.spec.luau` has no `:: any` ramp/`Levels` casts, no `ghostRate or ghostSpeed` fallback, runs the ramp-top bound unconditionally, loops the player-speed case to `levelsOf(Session.GAME_CONFIG) + 1`, and `c0177/narrowed.spec.luau` asserts guard count `0`. | .trackers/pickman/issues/active/c0342/c0342.md:46-55 | .trackers/pickman/issues/active/c0342/check.sh:9 | none |
| c0342:AC2: `tests/acceptance/f0125/speeds.spec.luau` passes. | .trackers/pickman/issues/active/c0342/c0342.md:46-50 | .trackers/pickman/issues/active/c0342/check.sh:10 | none |
| c0342:AC3: `tests/acceptance/c0177/narrowed.spec.luau` passes. | .trackers/pickman/issues/active/c0342/c0342.md:51-55 | .trackers/pickman/issues/active/c0342/check.sh:11 | none |
| c0342:AC4: None. | .trackers/pickman/issues/active/c0342/c0342.md:124 | .trackers/pickman/issues/active/c0342/check.sh:13 | none |
| c0342:AC5: None. | .trackers/pickman/issues/active/c0342/c0342.md:127 | .trackers/pickman/issues/active/c0342/check.sh:13 | none |

## Source files

| file | claims |
|---|---|
