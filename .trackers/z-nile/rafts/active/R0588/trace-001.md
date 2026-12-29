# Trace: R0588

Commit: 3416c6b76aa9fe443d4bfa0b361e75069615cdfb

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0842:P1: Remove the word god from the UI and rename God View to Grand Plan |  |  |  |
| c0842:AC1: `z-nile/app/live.js` and `.trackers/z-nile/tributaries.toml` contain zero occurrences of `god` (case-insensitive), and `z-nile/app/index.html` contains exactly one occurrence: the `if (a === "god")` -> `"plan"` redirect/alias inside `parseRoute()`. |  |  |  |
| c0842:AC2: In both `file://` and `http:` modes, `SURFACES` registers `"plan"` at `"#/plan"` titled `"Grand Plan..."` with zero `god`/`god.*` IDs, `R.plan` is exported (`R.god` is undefined), `#/plan` resolves to `view: "plan"`, `#/god` (initial load and post-load `hashchange`) resolves to `view: "plan"` and normalizes `location.hash` to `"#/plan"`, `#/god#t=<secret>`, `#/god&t=<secret>`, and `#/god/#t=<secret>` strip the token into owner memory and normalize to `"#/plan"`, and bare `#t=<secret>` normalizes to `"#/plan"`. |  |  |  |
| c0842:AC3: All five app node checks (`app-surfaces.node.js`, `app-live.node.js`, `app-links.node.js`, `app-md.node.js`, `setup-ui.node.js`) exit 0 against `z-nile/app` (and while sequestered in `check.sh`, `z-nile/app/elk.bundled.js` is unchanged against `origin/main`). |  |  |  |
| c0842:AC4: OC1: Open the live app in a browser at `#/god`, confirm the URL bar normalizes to `#/plan`, the view displays Grand Plan with no "god" / "God View" wording visible (including the `ui` tributary purpose), and existing panes/drawers render identically in both light and dark themes. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html |  |
| z-nile/app/live.js |  |
| z-nile/tests/acceptance/c0780/godview_narrow_test.go |  |
| z-nile/tests/acceptance/c0786/sidepane_talk_test.go |  |
| z-nile/tests/acceptance/c0812/grandplan_guards_test.go |  |
| z-nile/tests/acceptance/c0821/band_order_narrow_test.go |  |
| z-nile/tests/acceptance/c0822/svg_overlay_narrow_test.go |  |
| z-nile/tests/acceptance/c0827/gv_placements_narrow_test.go |  |
| z-nile/tests/acceptance/c0831/surfaces_narrow_test.go |  |
| z-nile/tests/acceptance/f0432/talk-ui.test.mjs |  |
| z-nile/tests/acceptance/f0446/stats-explorer-ui.test.mjs |  |
| z-nile/tests/acceptance/f0446/stats_hygiene_test.go |  |
| z-nile/tests/acceptance/f0482/app-owner-ui.node.js |  |
| z-nile/tests/acceptance/f0482/app-owner-ui.test.mjs |  |
| z-nile/tests/acceptance/f0562/app-explainer-staged.test.mjs |  |
| z-nile/tests/acceptance/f0566/godview-run-controls.test.mjs |  |
| z-nile/tests/acceptance/f0630/colours.test.mjs |  |
| z-nile/tests/acceptance/f0630/facts.mjs |  |
| z-nile/tests/acceptance/f0630/godview.test.mjs |  |
| z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs |  |
| z-nile/tests/acceptance/f0712/godview-elk.test.mjs |  |
| z-nile/tests/acceptance/f0745/temporal_god_view_test.go |  |
| z-nile/tests/acceptance/f0755/grand_plan_test.go |  |
| z-nile/tests/acceptance/f0756/cfd_metrics_test.go |  |
| z-nile/tests/acceptance/f0757/actions_drawer_test.go |  |
| z-nile/tests/acceptance/f0758/sidebar_detail_test.go |  |
| z-nile/tests/acceptance/f0815/ownership_test.go |  |
| z-nile/tests/tooling/app-links.node.js |  |
| z-nile/tests/tooling/app-live.node.js |  |
| z-nile/tests/tooling/app-surfaces.node.js |  |
