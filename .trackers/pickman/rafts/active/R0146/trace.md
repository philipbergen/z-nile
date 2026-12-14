# Trace: R0146

Commit: 80a7074b0d3cef59dd3eade510246097ba8f9c11

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0196:P1: Pin f0147's HUD pick counter (Hud.picksBox under the score) clear of f0158's danger ring dots on f0158's screens, in a unit case of its own, once both have landed: neither issue's executor may edit the other's sequestered or promoted spec, and f0147's design review 003 probe found no overlap on f0158's 15 screens | .trackers/pickman/issues/active/c0196/c0196.md:19, .trackers/pickman/issues/active/c0196/c0196.md:31-35 | pickman/tests/unit/Hud/picks-ring.spec.luau:107 | none |
| c0196:S1: A unit case in `pickman/tests/unit/Hud` (or beside f0158's ring unit specs): on each of f0158's sample screens and insets, desktop and touch, `Hud.picksBox(Touch.blocks(l).score)` meets no dot of the ring at its full extent (every sector lit). | .trackers/pickman/issues/active/c0196/c0196.md:26, .trackers/pickman/issues/active/c0196/c0196.md:32-34 | pickman/tests/unit/Hud/picks-ring.spec.luau:107 | none |
| c0196:S2: Recorded by f0147's design review 004 F4: the instruction lived only in f0147.md; this chore carries it whatever order f0147 and f0158 land in. | .trackers/pickman/issues/active/c0196/c0196.md:27, .trackers/pickman/issues/active/c0196/c0196.md:7 | .trackers/pickman/issues/active/c0196/check.sh:12 (provenance note, not a standalone runtime criterion; f0147 and f0158 are in done/ and AC1 runs the standalone spec) | none |
| c0196:AC1: `tests/unit/Hud/picks-ring.spec.luau` | .trackers/pickman/issues/active/c0196/c0196.md:48, .trackers/pickman/issues/active/c0196/c0196.md:34 | .trackers/pickman/issues/active/c0196/check.sh:12, pickman/tests/unit/Hud/picks-ring.spec.luau:107 | none |
| c0196:AC2: None. | .trackers/pickman/issues/active/c0196/c0196.md:50-51 (vacuous: no Judged criteria) | .trackers/pickman/issues/active/c0196/check.sh:12 (vacuous: no Judged criteria) | none |
| c0196:AC3: None. | .trackers/pickman/issues/active/c0196/c0196.md:53-54 (vacuous: no Observed criteria) | .trackers/pickman/issues/active/c0196/check.sh:12 (vacuous: no Observed criteria) | none |

## Source files

| file | claims |
|---|---|
