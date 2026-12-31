# Trace: R0618

Commit: d58e86f47b43795f6d81ad4e8eefe01debd8dac3

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0864:P1: Require real headless browser rendering, layout/overlap/console-error checks, and visual screenshot inspection (e.g. omarchy agent look page / headless Chromium CDP) for all z-nile/app UI changes across design, execution, review, and check.sh | .trackers/z-nile/issues/active/f0864/f0864.md:50 | .trackers/z-nile/issues/active/f0864/check.sh:92 | z-nile/tests/tooling/app-visual.node.js:523 |
| f0864:AC1: Zero-npm-dep headless browser helper app-visual.node.js renders z-nile/app cleanly, writes PNG screenshots only under .cache/.tmp/ with zero GUI popups, and fails closed when browser is missing | .trackers/z-nile/issues/active/f0864/f0864.md:52 | .trackers/z-nile/issues/active/f0864/check.sh:92 | z-nile/tests/tooling/app-visual.node.js:105 |
| f0864:AC2: app-visual.node.js exits non-zero with FAIL diagnostics on console errors, viewport occlusion, crushed .gv-river height, open .gv-sidepane overlapping .gp-grid, and dangling #gp-overlay-svg endpoints | .trackers/z-nile/issues/active/f0864/f0864.md:69 | .trackers/z-nile/issues/active/f0864/check.sh:93 | z-nile/tests/tooling/app-visual.node.js:176 |
| f0864:AC3: z-nile/check.sh wires the app visual (browser) stage for --full and UI-touching --affected/--static runs without altering APP_NODE or app_page_wanted | .trackers/z-nile/issues/active/f0864/f0864.md:86 | .trackers/z-nile/issues/active/f0864/check.sh:94 | z-nile/check.sh:260 |
| f0864:AC4: z-design, zz-execute, zz-review, and zz-test skills require real-browser visual checks and screenshot inspection for z-nile/app UI tickets, document interactive and dispatched agy visual inspection, and clarify zz-test No browsers guard | .trackers/z-nile/issues/active/f0864/f0864.md:94 | .trackers/z-nile/issues/active/f0864/check.sh:95 | z-nile/tests/tooling/app-visual.node.js:1 |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh | f0864:P1, f0864:AC3 |
| z-nile/tests/tooling/app-visual-unit.node.js | f0864:AC1, f0864:AC2 |
| z-nile/tests/tooling/app-visual.node.js | f0864:P1, f0864:AC1, f0864:AC2 |
