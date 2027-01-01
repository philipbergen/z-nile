# Trace: R0613

Commit: 8531ab48d0bc0ef5caa462a2e0f3fa49fe4c5d2d

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0861:P1: Queue drawer is forced open whenever stale.length > 0 with no max-height/scroll, crushing .gv-river off-screen with a wall of expired claims and Skipped rows | .trackers/z-nile/issues/active/d0861/d0861.md:50-57 | .trackers/z-nile/issues/active/d0861/check.sh:42, .trackers/z-nile/issues/active/d0861/check.sh:44, .trackers/z-nile/issues/active/d0861/check.sh:46 (TestAC1_QueueDrawerClosedByDefaultAndToggles, TestAC2_QueueDrawerBoundedCSSAndTokens, TestAC3_HeadlessBrowserRiverVisibleWith15ExpiredClaims) | z-nile/app/live.js:7258, z-nile/app/index.html:196-198 |
| d0861:AC1: `.gv-queue-drawer` is not rendered when `QF.open` is false even when `stale.length > 0`, the stale-claim chip remains visible, and clicking `[data-gv-act="queue-toggle"]` opens and closes the drawer cleanly with matching `aria-expanded` and label (`Queue` / `Hide queue`). | .trackers/z-nile/issues/active/d0861/d0861.md:50 | .trackers/z-nile/issues/active/d0861/check.sh:42 (TestAC1_QueueDrawerClosedByDefaultAndToggles) | z-nile/app/live.js:7241-7244, z-nile/app/live.js:7258 |
| d0861:AC2: `z-nile/app/index.html` defines `.gv-queue-drawer` with bounded `max-height` and `overflow-y: auto` (or `overflow: auto`) and `.gv-run-controls` with `flex: none`, using only CSS custom property tokens (no literal colors, no purple). | .trackers/z-nile/issues/active/d0861/d0861.md:51-56 | .trackers/z-nile/issues/active/d0861/check.sh:44 (TestAC2_QueueDrawerBoundedCSSAndTokens) | z-nile/app/index.html:196-198 |
| d0861:AC3: In headless Chrome/Chromium at `1440x900` with 15 expired claims served from a local `httptest` server, `.gv-river` has `height >= 360px` and `top < 500px` both on initial load and with the Queue drawer toggled open (where `.gv-queue-drawer` height is `<= 275px` and scrollable), with zero JS console errors (excluding `/favicon.ico` tracked by `f0852`), and saves verification PNGs under `.cache/.tmp/`. | .trackers/z-nile/issues/active/d0861/d0861.md:57 | .trackers/z-nile/issues/active/d0861/check.sh:46 (TestAC3_HeadlessBrowserRiverVisibleWith15ExpiredClaims) | z-nile/app/live.js:7258, z-nile/app/index.html:196-198 |
| d0861:AC4: Existing `app-surfaces.node.js` (`page`), `app-live.node.js`, and `f0566/godview-run-controls.test.mjs` remain green. | .trackers/z-nile/issues/active/d0861/d0861.md:97 | .trackers/z-nile/issues/active/d0861/check.sh:48 (TestAC4_RegressionsGreen) | z-nile/app/live.js:7258, z-nile/app/index.html:196-198 |
| d0861:AC5: none | .trackers/z-nile/issues/active/d0861/d0861.md:116 (not a criterion; derived from Judged `- none`) | .trackers/z-nile/issues/active/d0861/check.sh:51 (not a checked criterion; derived from Judged `- none`) | z-nile/app/live.js:7258 (not a criterion; derived from Judged `- none`) |
| d0861:AC6: OC1: Open `./zn app` with stale claims present, confirm the river DAG is visible immediately on load, click `Queue` to verify the drawer scrolls internally without crushing the river, and click `Hide queue` to collapse it. | .trackers/z-nile/issues/active/d0861/d0861.md:119 (Observed criterion OC1) | .trackers/z-nile/issues/active/d0861/check.sh:46 (automated headless browser proxy for Observed OC1; manual check in `zn app`) | z-nile/app/live.js:7258, z-nile/app/index.html:196-198 |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | d0861:P1, d0861:AC2, d0861:AC3, d0861:AC4, d0861:AC6 |
| z-nile/app/live.js | d0861:P1, d0861:AC1, d0861:AC3, d0861:AC4, d0861:AC6 |
