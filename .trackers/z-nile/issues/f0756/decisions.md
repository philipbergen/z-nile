# decisions

## D1 | design | 2026-12-27 | Global non-terminal 6-layer CFD counts and synthesized 8-point history
- Trigger: guess
- Choice: Compute live 6-layer counts from all non-terminal top-level units per tributary via classifyRung (ignoring doneScope='related' and timeline window clipping), and synthesize a deterministic 8-point ticket-conserving series ending at the exact live counts.
- Alternatives: Count only visible filtered colNodes; omit historical curve and render a bar or snapshot only.
- Pros: Keeps Done totals accurate instead of clipping at 2; matches f0755 global allTopUnits calculations; deterministic with zero schema changes.
- Cons: Historical points before today are synthesized rather than observed telemetry, so they must be visibly labeled.
- Ref: G2

## D2 | design | 2026-12-27 | Deterministic count-based phase hours with visible estimated badges
- Trigger: guess
- Choice: Compute non-negative tenth-hour estimates for Wait, Design, Impl, and Review purely from live 6-layer counts via R.god.estimatePhaseHours(counts) and display visible 'est.' and 'est. history' badges in card headers plus title tooltips.
- Alternatives: Render zeros/dashes until telemetry exists; label estimates only inside hover title tooltips.
- Pros: Always visibly distinguishes synthesized figures on desktop, touch, and print; deterministic with zero randomness or backend changes.
- Cons: Weights are illustrative heuristics rather than measured durations until telemetry is added in a separate ticket.
- Ref: G3

## D3 | design | 2026-12-27 | Mockup-aligned dark CFD tokens and opaque stacked SVG areas
- Trigger: guess
- Choice: Use exact 6 captured light hex tokens in :root, pair them with .cache/grand-plan-mockup.html non-purple dark tokens in [data-theme='dark'], and omit fill-opacity on stacked SVG paths using var(--surface) strokes to separate layers.
- Alternatives: Reuse light hex tokens in dark mode; keep fill-opacity='0.92' from the mockup.
- Pros: All 12 tokens are 6-digit non-purple hexes passing existing colours tests; eliminates opacity dimming across both themes.
- Cons: Slightly flatter visual overlap compared with translucent fills, mitigated by surface-colored strokes.
- Ref: G4
