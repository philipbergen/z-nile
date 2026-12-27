# Trace: R0551

Commit: 19100aa812b97f6854e4c7fd6482764901c4ad04

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0755:P1: The current God View canvas in `z-nile/app/{index.html,live.js}` does not group work by cross-tributary blocking status (Blocked, Blocking Critical Path, Running Now, Most Recent, Done) or fit all tributaries in a viewport without horizontal scrolling, making it slow for the owner to spot which tributary is stalling another or waiting on a click. | `.trackers/z-nile/issues/active/f0755/f0755.md:60` | `.trackers/z-nile/issues/active/f0755/check.sh:55`, `.trackers/z-nile/issues/active/f0755/check.sh:57` | `z-nile/app/live.js:2294`, `z-nile/app/live.js:2621`, `z-nile/app/index.html:327` |
| f0755:S1: Replace the God View canvas in `z-nile/app/{index.html,live.js}` with the Grand Plan 1–3 column responsive tributary grid using the gold-e light/dark theme (`#0f172a` / `#f8fafc` surfaces, zero purple hex/CSS values), exclusive cross-tributary placement (`Blocked` -> `Blocking Critical Path` -> `Running Now` -> `Most Recent` by `last_run` descending) separated by a green Done divider, `<- trib` / `-> trib` pills, and the existing live data and `f0482` one-click approval wiring. | `.trackers/z-nile/issues/active/f0755/f0755.md:60` | `.trackers/z-nile/issues/active/f0755/check.sh:55` | `z-nile/app/live.js:2577`, `z-nile/app/live.js:3510`, `z-nile/app/index.html:316` |
| f0755:AC1: exclusive cross-tributary placement orders Blocked, Blocking Critical Path, Running Now, Most Recent by last_run descending, and Done below a green divider | `.trackers/z-nile/issues/active/f0755/f0755.md:61` | `.trackers/z-nile/issues/active/f0755/check.sh:55` | `z-nile/app/live.js:1688`, `z-nile/app/live.js:2294`, `z-nile/app/live.js:2641` |
| f0755:AC2: default grand-plan layout uses responsive 1-3 column grid with zero horizontal scroll, merged tributaries, cross-trib pills, jump clearing filters, and zero DOM measurement | `.trackers/z-nile/issues/active/f0755/f0755.md:63` | `.trackers/z-nile/issues/active/f0755/check.sh:57` | `z-nile/app/index.html:316`, `z-nile/app/index.html:327`, `z-nile/app/live.js:2577`, `z-nile/app/live.js:3510` |
| f0755:AC3: gold-e light/dark theme tokens keep WCAG contrast, zero purple, zero literal colors or opacity dimming in .gv-*/.gp-* CSS, and clean file:// and http: renders | `.trackers/z-nile/issues/active/f0755/f0755.md:65` | `.trackers/z-nile/issues/active/f0755/check.sh:59` | `z-nile/app/index.html:316` |
| f0755:AC4: existing live endpoints, 13 god.* slots, and f0482 owner-verified approval wiring remain intact with no new endpoints or browser storage | `.trackers/z-nile/issues/active/f0755/f0755.md:65` | `.trackers/z-nile/issues/active/f0755/check.sh:61` | `z-nile/app/live.js:2621`, `z-nile/app/live.js:3139` |
| f0755:AC5: existing app-surfaces, app-links, app-live, f0482, colours, f0630, f0703, and f0712 suites pass on z-nile/app | `.trackers/z-nile/issues/active/f0755/f0755.md:107` | `.trackers/z-nile/issues/active/f0755/check.sh:63` | `z-nile/tests/tooling/app-live.node.js:119` |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | f0755:P1, f0755:S1, f0755:AC2, f0755:AC3 |
| z-nile/app/live.js | f0755:P1, f0755:S1, f0755:AC1, f0755:AC2, f0755:AC4 |
| z-nile/tests/acceptance/f0630/godview.test.mjs | f0755:AC5 |
| z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs | f0755:AC5 |
| z-nile/tests/acceptance/f0712/godview-elk.test.mjs | f0755:AC5 |
| z-nile/tests/tooling/app-live.node.js | f0755:AC5 |
