# decisions

## D1 | design | 2026-12-31 | Isolate #/stats explorer IDs (#stv-*) from Grand Plan pane (#st-*)
- Trigger: choice
- Choice: Use #stv-* / data-stv-* IDs and independent STV state while sharing ST.resp/ST.etag/ST.views cache with .gv-stats-pane
- Alternatives: Reuse #st-* IDs from .gv-stats-pane; duplicate /api/stats fetch state independently
- Pros: Prevents duplicate HTML IDs when f0872 keeps all five view containers mounted; keeps .gv-stats-pane completely untouched; avoids duplicate network fetches
- Cons: Adds a small set of #stv-* listener branches in live.js
- Ref: none

## D2 | design | 2026-12-31 | Keep all #/stats rendering and CSS inside z-nile/app/live.js
- Trigger: choice
- Choice: Export R.stats.fullView, STATS_VIEW_RULES, and STATS_VIEW_CSS in z-nile/app/live.js without editing z-nile/app/index.html
- Alternatives: Add inline styles or markup to z-nile/app/index.html
- Pros: Matches f0446 STATS_RULES/STATS_CSS pattern; avoids merge conflicts with f0872 on index.html
- Cons: Relies on f0872 providing [data-view-slot="stats"] and #/stats route
- Ref: none

## D3 | design | 2026-12-31 | Fail-closed hash route validation for f0875 bottleneck links
- Trigger: assumption
- Choice: Render f0875 target routes verbatim only when starting with #/ and HTML-escaped, falling back to plain text otherwise
- Alternatives: Render raw href without validation; recompute #/inbox routes locally from f0873
- Pros: Prevents XSS from malformed routes while honoring f0879 Non-goal of zero f0873 coupling
- Cons: Non-hash routes render as text instead of links
- Ref: none
