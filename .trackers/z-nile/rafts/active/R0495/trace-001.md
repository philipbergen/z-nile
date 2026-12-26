# Trace: R0495

Commit: d5a0d8a56c631992e1f2ea3f4276d2ecbdda1f49

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0780:P1: Narrow f0630/f0703/f0712/c0705 layout and mock assertions for Grand Plan and live God View slots | .trackers/z-nile/issues/active/c0780/c0780.md:45 | .trackers/z-nile/issues/active/c0780/check.sh:55, .trackers/z-nile/issues/active/c0780/check.sh:57, .trackers/z-nile/issues/active/c0780/check.sh:59, .trackers/z-nile/issues/active/c0780/check.sh:61 | z-nile/tests/acceptance/f0630/godview.test.mjs:391, z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs:242, z-nile/tests/acceptance/f0712/godview-elk.test.mjs:191 |
| c0780:AC1: godview.test.mjs accepts non-empty live slots (god.run-controls, god.outbox-staged, god.sidepane-explainer, god.sidepane-run, god.stats), rejects empty live slots, keeps unreplaced mocks strict, and retargets AC12 m-iso to god.bundling | .trackers/z-nile/issues/active/c0780/c0780.md:59 | .trackers/z-nile/issues/active/c0780/check.sh:55 | z-nile/tests/acceptance/f0630/godview.test.mjs:516, z-nile/tests/acceptance/f0630/godview.test.mjs:554, z-nile/tests/acceptance/f0630/godview.test.mjs:670, z-nile/tests/acceptance/f0630/godview.test.mjs:712, z-nile/tests/acceptance/f0630/godview.test.mjs:855 |
| c0780:AC2: f0630 AC4, f0703 AC2-AC5, and f0712 AC1-AC2 accept valid Grand Plan 1-3 column grids while rejecting invalid 4-column grids | .trackers/z-nile/issues/active/c0780/c0780.md:48 | .trackers/z-nile/issues/active/c0780/check.sh:57 | z-nile/tests/acceptance/f0630/godview.test.mjs:391, z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs:242, z-nile/tests/acceptance/f0712/godview-elk.test.mjs:191 |
| c0780:AC3: c0705/narrowed.spec.luau pins if (runMark) { with kept AC5 anchors intact, done/f0630/check.sh refreshes only G=, and no undeclared production or harness file changes | .trackers/z-nile/issues/active/c0780/c0780.md:114 | .trackers/z-nile/issues/active/c0780/check.sh:59 | z-nile/tests/acceptance/f0630/godview.test.mjs:517 |
| c0780:AC4: narrowed f0630, f0703, f0712, and c0705 suites all pass on z-nile/app | .trackers/z-nile/issues/active/c0780/c0780.md:188 | .trackers/z-nile/issues/active/c0780/check.sh:61 | z-nile/tests/acceptance/f0630/godview.test.mjs:391, z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs:242, z-nile/tests/acceptance/f0712/godview-elk.test.mjs:191 |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/f0630/godview.test.mjs | c0780:P1, c0780:AC1, c0780:AC2, c0780:AC3, c0780:AC4 |
| z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs | c0780:P1, c0780:AC2, c0780:AC4 |
| z-nile/tests/acceptance/f0712/godview-elk.test.mjs | c0780:P1, c0780:AC2, c0780:AC4 |
