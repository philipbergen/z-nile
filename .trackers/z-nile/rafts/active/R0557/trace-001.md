# Trace: R0557

Commit: 1c7571730ad8ca1891b7f20871e33309bc61bff3

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0812:P1: c0780 narrowed f0630/f0703/f0712 for Grand Plan mode, but left two harness defects that block f0755 (R0551) final review: |  |  |  |
| c0812:P2: `h.elOf("svg.gv-edges")` and `h.elOf('.gv-river .gv-portal [data-gv-jump="f0041"]')` return a truthy EMPTY stub in `app-page-harness.js` instead of `null`, so presence guards always enter the dead branch in Grand Plan mode. |  |  |  |
| c0812:P3: `f0703/tributary-tiers.test.mjs` AC5 reads `eCross` without an `if (!grandPlan)` guard. |  |  |  |
| c0812:P4: Also refresh `G=` in `.trackers/z-nile/issues/done/f0630/check.sh` to match the updated masked SHA-256 digest of `f0630/godview.test.mjs` + `page-harness.mjs` + `facts.mjs`. |  |  |  |
| c0812:S1: Replace `h.elOf("svg.gv-edges")` presence guards with `h.all("svg.gv-edges").length > 0` in `f0630/godview.test.mjs` (2 sites), `f0703/tributary-tiers.test.mjs` (1 site), and `f0712/godview-elk.test.mjs` (1 site); replace `h.elOf('.gv-river .gv-portal [data-gv-jump="f0041"]')` with `h.all(...)[0]` in `f0712/godview-elk.test.mjs`; wrap `eCross` assertions in `if (!grandPlan)` in `f0703/tributary-tiers.test.mjs` AC5; and refresh `G=` in `.trackers/z-nile/issues/done/f0630/check.sh`. |  |  |  |
| c0812:S2: Overrides: `z-nile/tests/acceptance/f0630/godview.test.mjs` (c0812), `z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs` (c0812), `z-nile/tests/acceptance/f0712/godview-elk.test.mjs` (c0812), `.trackers/z-nile/issues/done/f0630/check.sh` (c0812) |  |  |  |
| c0812:AC1: f0630 AC4, f0703 AC3/AC5, and f0712 AC2 pass on Grand Plan without svg.gv-edges or .gv-portal, and f0712 AC2 fails closed when no jump link exists |  |  |  |
| c0812:AC2: done/f0630/check.sh refreshes only G= to match the masked digest, keeps C= unchanged, and no undeclared production or harness file changes |  |  |  |
| c0812:AC3: f0630, f0703, f0712, and c0705 promoted suites all pass on unchanged z-nile/app |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/f0630/godview.test.mjs |  |
| z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs |  |
| z-nile/tests/acceptance/f0712/godview-elk.test.mjs |  |
