# Trace: R0566

Commit: 8490ff63235e199933bd1d2dfa3310ba7c3522f4

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0756:P1: Grand Plan tributary cards in `z-nile/app/{index.html,live.js}` do not yet display per-card 6-layer stacked-area CFD/burndown charts or per-phase hours (Wait, Design, Impl, Review), making cross-tributary blocking and remaining work status hard to assess at a glance. |  |  |  |
| f0756:S1: Add per-card 6-layer stacked-area CFD/burndown charts (`Done` `#22c55e`, `Run` `#38bdf8`, `Blk'ing` `#fbbf24`, `Blkd` `#fb7185`, `Ready` `#2dd4bf`, `Draft` `#e7e5e4`) with a wrapping live-count legend and Wait/Design/Impl/Review phase hours—clearly labeled as estimated/synthesized until per-phase telemetry exists—to Grand Plan tributary cards in `z-nile/app/{index.html,live.js}`, following `f0755` and `.cache/grand-plan-mockup.html`. |  |  |  |
| f0756:AC1: pure CFD_LAYERS, buildCfdSeries, and estimatePhaseHours produce deterministic ticket-conserving 6-layer series ending at live classifyRung counts and non-negative synthesized phase hours |  |  |  |
| f0756:AC2: each Grand Plan tributary card renders a 6-layer stacked-area CFD SVG, wrapping live-count legend, and 4-cell phase-hours grid visibly labeled as estimated/synthesized |  |  |  |
| f0756:AC3: :root and dark theme define all 6 non-purple --cfd-* tokens and .gp-cfd-*/.gp-phase-*/.gp-est-* CSS uses theme tokens only with zero literal colors, purple names, or opacity dimming |  |  |  |
| f0756:AC4: Grand Plan CFD and phase hours add zero new HTTP endpoints, zero browser storage, zero DOM measurement APIs, and render cleanly in light and dark themes |  |  |  |
| f0756:AC5: existing app-surfaces, app-links, app-live, f0482, f0580/colours, and f0630/colours suites pass on z-nile/app |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html |  |
| z-nile/app/live.js |  |
