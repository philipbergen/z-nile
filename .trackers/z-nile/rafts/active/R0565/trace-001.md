# Trace: R0565

Commit: c251a5bef18dbde82463b43bad7968a2a654cb3e

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0822:P1: f0757 renders pixel-accurate straight SVG connector lines between the left Actions drawer and variable-height Grand Plan tributary cards, which requires `getBoundingClientRect` inside an isolated SVG overlay helper; existing regex checks ban it globally across `z-nile/app/live.js`. | .trackers/z-nile/issues/active/c0822/c0822.md:50 | .trackers/z-nile/issues/active/c0822/check.sh:93 (`TestAC1_AllowedInOverlayHelperOnly`) | z-nile/tests/acceptance/f0588/list.test.mjs:153, z-nile/tests/acceptance/f0630/godview.test.mjs:370, z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs:358, z-nile/tests/acceptance/f0755/grand_plan_test.go:247, z-nile/tests/tooling/app-live.node.js:96 |
| c0822:S1: Narrow the global DOM-measurement regex checks in `f0588/list.test.mjs`, `f0630/godview.test.mjs` (updating `G=` in `done/f0630/check.sh`), `f0703/tributary-tiers.test.mjs`, and `f0755/grand_plan_test.go` so only the dedicated SVG connector overlay helper may read `getBoundingClientRect`. | .trackers/z-nile/issues/active/c0822/c0822.md:80 | .trackers/z-nile/issues/active/c0822/check.sh:93 (`TestAC1_AllowedInOverlayHelperOnly`), .trackers/z-nile/issues/active/c0822/check.sh:97 (`TestAC3_DigestsAndNoProdChanges`) | z-nile/tests/acceptance/f0588/list.test.mjs:271, z-nile/tests/acceptance/f0630/godview.test.mjs:886, z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs:493, z-nile/tests/acceptance/f0755/grand_plan_test.go:222, z-nile/tests/tooling/app-live.node.js:74 |
| c0822:S2: Overrides: `z-nile/tests/acceptance/f0588/list.test.mjs` (c0822), `z-nile/tests/acceptance/f0630/godview.test.mjs` (c0822), `z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs` (c0822), `z-nile/tests/acceptance/f0755/grand_plan_test.go` (c0822), `.trackers/z-nile/issues/done/f0630/check.sh` (c0822) | .trackers/z-nile/issues/active/c0822/c0822.md:160 | .trackers/z-nile/issues/active/c0822/check.sh:97 (`TestAC3_DigestsAndNoProdChanges`) | z-nile/tests/acceptance/f0588/list.test.mjs:153, z-nile/tests/acceptance/f0630/godview.test.mjs:370, z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs:358, z-nile/tests/acceptance/f0755/grand_plan_test.go:247 |
| c0822:AC1: all five DOM-measurement checks allow getBoundingClientRect solely inside a single measureSvgOverlayLines function placed after function install( | .trackers/z-nile/issues/active/c0822/c0822.md:50 | .trackers/z-nile/issues/active/c0822/check.sh:93 (`TestAC1_AllowedInOverlayHelperOnly`) | z-nile/tests/acceptance/f0588/list.test.mjs:271, z-nile/tests/acceptance/f0630/godview.test.mjs:886, z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs:493, z-nile/tests/acceptance/f0755/grand_plan_test.go:222, z-nile/tests/tooling/app-live.node.js:74 |
| c0822:AC2: all five DOM-measurement checks fail closed on getBoundingClientRect outside the helper body and on offsetHeight, offsetTop, clientHeight, or ResizeObserver anywhere | .trackers/z-nile/issues/active/c0822/c0822.md:103 | .trackers/z-nile/issues/active/c0822/check.sh:95 (`TestAC2_RejectsMeasurementsOutsideHelper`) | z-nile/tests/acceptance/f0588/list.test.mjs:152, z-nile/tests/acceptance/f0630/godview.test.mjs:367, z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs:355, z-nile/tests/acceptance/f0755/grand_plan_test.go:244, z-nile/tests/tooling/app-live.node.js:96 |
| c0822:AC3: done/f0588/check.sh L= and done/f0630/check.sh G= match masked digests, C= is unchanged, and no undeclared production or harness file changes | .trackers/z-nile/issues/active/c0822/c0822.md:97 | .trackers/z-nile/issues/active/c0822/check.sh:97 (`TestAC3_DigestsAndNoProdChanges`) | z-nile/tests/acceptance/f0588/list.test.mjs:153, z-nile/tests/acceptance/f0630/godview.test.mjs:370 |
| c0822:AC4: narrowed f0588, f0630, f0703, app-live, and f0755 AC2 checks pass on unchanged z-nile/app | .trackers/z-nile/issues/active/c0822/c0822.md:166 | .trackers/z-nile/issues/active/c0822/check.sh:99 (`run_suites`) | z-nile/tests/acceptance/f0588/list.test.mjs:153, z-nile/tests/acceptance/f0630/godview.test.mjs:370, z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs:358, z-nile/tests/acceptance/f0755/grand_plan_test.go:247, z-nile/tests/tooling/app-live.node.js:96 |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/f0588/list.test.mjs | c0822:P1, c0822:S1, c0822:S2, c0822:AC1, c0822:AC2, c0822:AC3, c0822:AC4 |
| z-nile/tests/acceptance/f0630/godview.test.mjs | c0822:P1, c0822:S1, c0822:S2, c0822:AC1, c0822:AC2, c0822:AC3, c0822:AC4 |
| z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs | c0822:P1, c0822:S1, c0822:S2, c0822:AC1, c0822:AC2, c0822:AC4 |
| z-nile/tests/acceptance/f0755/grand_plan_test.go | c0822:P1, c0822:S1, c0822:S2, c0822:AC1, c0822:AC2, c0822:AC4 |
| z-nile/tests/tooling/app-live.node.js | c0822:P1, c0822:S1, c0822:AC1, c0822:AC2, c0822:AC4 |
