# Trace: R0566

Commit: 8490ff63235e199933bd1d2dfa3310ba7c3522f4

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0756:P1: Grand Plan tributary cards in `z-nile/app/{index.html,live.js}` do not yet display per-card 6-layer stacked-area CFD/burndown charts or per-phase hours (Wait, Design, Impl, Review), making cross-tributary blocking and remaining work status hard to assess at a glance. | .trackers/z-nile/issues/active/f0756/f0756.md:49 | .trackers/z-nile/issues/active/f0756/check.sh:54 (TestAC2_CardCfdLegendAndEstimatedPhaseHours) | z-nile/app/live.js:2691 |
| f0756:S1: Add per-card 6-layer stacked-area CFD/burndown charts (`Done` `#22c55e`, `Run` `#38bdf8`, `Blk'ing` `#fbbf24`, `Blkd` `#fb7185`, `Ready` `#2dd4bf`, `Draft` `#e7e5e4`) with a wrapping live-count legend and Wait/Design/Impl/Review phase hours—clearly labeled as estimated/synthesized until per-phase telemetry exists—to Grand Plan tributary cards in `z-nile/app/{index.html,live.js}`, following `f0755` and `.cache/grand-plan-mockup.html`. | .trackers/z-nile/issues/active/f0756/f0756.md:68 | .trackers/z-nile/issues/active/f0756/check.sh:54 (TestAC2_CardCfdLegendAndEstimatedPhaseHours) | z-nile/app/live.js:2691, z-nile/app/index.html:32 |
| f0756:AC1: pure CFD_LAYERS, buildCfdSeries, and estimatePhaseHours produce deterministic ticket-conserving 6-layer series ending at live classifyRung counts and non-negative synthesized phase hours | .trackers/z-nile/issues/active/f0756/f0756.md:69 | .trackers/z-nile/issues/active/f0756/check.sh:52 (TestAC1_PureCfdAndPhaseHelpers) | z-nile/app/live.js:1691, z-nile/app/live.js:1719, z-nile/app/live.js:1767, z-nile/app/live.js:2010, z-nile/app/live.js:3307 |
| f0756:AC2: each Grand Plan tributary card renders a 6-layer stacked-area CFD SVG, wrapping live-count legend, and 4-cell phase-hours grid visibly labeled as estimated/synthesized | .trackers/z-nile/issues/active/f0756/f0756.md:72 | .trackers/z-nile/issues/active/f0756/check.sh:54 (TestAC2_CardCfdLegendAndEstimatedPhaseHours) | z-nile/app/live.js:2691, z-nile/app/live.js:2773 |
| f0756:AC3: :root and dark theme define all 6 non-purple --cfd-* tokens and .gp-cfd-*/.gp-phase-*/.gp-est-* CSS uses theme tokens only with zero literal colors, purple names, or opacity dimming | .trackers/z-nile/issues/active/f0756/f0756.md:73 | .trackers/z-nile/issues/active/f0756/check.sh:56 (TestAC3_CfdTokensAndThemeCompliance) | z-nile/app/index.html:32, z-nile/app/index.html:46, z-nile/app/index.html:335 |
| f0756:AC4: Grand Plan CFD and phase hours add zero new HTTP endpoints, zero browser storage, zero DOM measurement APIs, and render cleanly in light and dark themes | .trackers/z-nile/issues/active/f0756/f0756.md:62 | .trackers/z-nile/issues/active/f0756/check.sh:58 (TestAC4_NoNewEndpointsStorageOrDomMeasure) | z-nile/app/live.js:2691, z-nile/app/index.html:32 |
| f0756:AC5: existing app-surfaces, app-links, app-live, f0482, f0580/colours, and f0630/colours suites pass on z-nile/app | .trackers/z-nile/issues/active/f0756/f0756.md:124 | .trackers/z-nile/issues/active/f0756/check.sh:60 (run_existing_suites) | z-nile/app/index.html:32, z-nile/app/live.js:1691 |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | f0756:S1, f0756:AC3, f0756:AC4, f0756:AC5 |
| z-nile/app/live.js | f0756:P1, f0756:S1, f0756:AC1, f0756:AC2, f0756:AC4, f0756:AC5 |
