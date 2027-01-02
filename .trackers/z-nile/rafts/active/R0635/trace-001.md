# Trace: R0635

Commit: 0bf74c7e49bcd72d0e967107d224b4bf5bb1d3e3

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0872:P1: Instant (<0.1s) 5-view SPA shell (Grand Plan, Inbox, Outbox, Stats, Progress Report), SWR boot cache, and zero-refetch switching | .trackers/z-nile/issues/active/f0872/f0872.md:35 (Solution; the captured SWR boot cache sits in Non-goals with no owner ruling: final review F1) | .trackers/z-nile/issues/active/f0872/check.sh:58 (case TestAC4_HeadlessChromiumZeroRefetchAndSub100msSwitch) | z-nile/app/live.js:6279 |
| f0872:AC1: persistent single-row top navigation bar routes all five views with `#/god` alias, live indicator, and manual Refresh button. | .trackers/z-nile/issues/active/f0872/f0872.md:67 | .trackers/z-nile/issues/active/f0872/check.sh:52 (case TestAC1_TopNavRoutesAndAlias) | z-nile/app/index.html:725 |
| f0872:AC2: keyboard shortcuts (`g p`, `g i`, `g o`, `g s`, `g r`, and `1`–`5`) switch views and ignore editable elements (`input`, `textarea`, `select`, `[contenteditable]`) and modifier keys. | .trackers/z-nile/issues/active/f0872/f0872.md:59 | .trackers/z-nile/issues/active/f0872/check.sh:54 (case TestAC2_KeyboardNavigationAndEditableGuard) | z-nile/app/live.js:4850 |
| f0872:AC3: all five view containers remain mounted with empty non-plan mount slots (`data-view-slot="inbox/outbox/stats/reports"`), live deduped Inbox badge (hidden when zero or unloaded), initially hidden Outbox badge, and preserved Grand Plan `.gv-shell` DOM identity. | .trackers/z-nile/issues/active/f0872/f0872.md:72 | .trackers/z-nile/issues/active/f0872/check.sh:56 (case TestAC3_MountSlotsAndBadges) | z-nile/app/live.js:6639 |
| f0872:AC4: headless Chromium against a local fixture snapshot confirms zero `/api/*` network requests on view switch, preserved Grand Plan `.gv-shell` DOM identity, and `< 100 ms` switch latency measured via `performance.now()` to the next `requestAnimationFrame` callback. | .trackers/z-nile/issues/active/f0872/f0872.md:40 | .trackers/z-nile/issues/active/f0872/check.sh:58 (case TestAC4_HeadlessChromiumZeroRefetchAndSub100msSwitch) | z-nile/app/live.js:8896 |
| f0872:AC5: gold-e CSS tokens without new colours, purple, literal colours, or opacity dimming, zero web storage/cookie access in `live.js`, and existing app suites (`app-surfaces.node.js`, `app-links.node.js`, `app-live.node.js`, `f0630/colours.test.mjs`, `f0630/godview.test.mjs`) pass. | .trackers/z-nile/issues/active/f0872/f0872.md:79 | .trackers/z-nile/issues/active/f0872/check.sh:60 (run_ac5_suites: TestAC5_GoldETokensAndExistingAppSuites and the five named app suites) | z-nile/app/index.html:469 |
| f0872:AC6: None. | .trackers/z-nile/issues/active/f0872/f0872.md:168 (Judged: None, nothing to rule) | .trackers/z-nile/issues/active/f0872/check.sh:63 (finish; no Judged criterion has a check) | z-nile/app/index.html:469 |
| f0872:AC7: OC1: Open `.trackers/z-nile/issues/f0872/mockup/index.html` in a browser and confirm the five-view top navigation bar, keyboard shortcuts, and preserved Grand Plan filter input look clean in both light and dark themes with zero purple. | .trackers/z-nile/issues/active/f0872/f0872.md:172 | .trackers/z-nile/issues/active/f0872/check.sh:60 (the measurable proxy: gold-e tokens and zero purple; the Observed look itself is by hand) | z-nile/app/index.html:469 |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | f0872:AC1, f0872:AC3, f0872:AC5, f0872:AC7 |
| z-nile/app/live.js | f0872:P1, f0872:AC1, f0872:AC2, f0872:AC3, f0872:AC4, f0872:AC5 |
| z-nile/tests/tooling/app-surfaces.node.js | f0872:AC1, f0872:AC5 |
