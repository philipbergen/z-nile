# Trace: R0564

Commit: 15480af6e10994a4e41fdbe0cf6e848b2c1a9609

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0758:P1: Clicking a tributary in Grand Plan (`z-nile/app/{index.html,live.js}`) does not expand its existing description, rafts, loose tickets, or cross-tributary dependencies in the right sidebar, and clicking a raft or ticket does not open a navigable full-detail view. | .trackers/z-nile/issues/active/f0758/f0758.md:48 | .trackers/z-nile/issues/active/f0758/check.sh:56 | z-nile/app/live.js:2833 |
| f0758:S1: Add the right-sidebar drill-down to Grand Plan in `z-nile/app/{index.html,live.js}` (following f0755 and prototyped in `.cache/grand-plan-mockup.html`) so clicking a tributary expands its existing description, rafts, loose tickets, and cross-tributary dependencies without horizontal overflow or vertical card clipping, clicking any raft header or ticket row replaces the sidebar with full detail (Problem/Solution/Theme, metadata, dependencies, reverse unblocks) where every ticket and raft identifier is clickable to navigate further, and a Back button at the top restores the tributary list and its previous scroll position. | .trackers/z-nile/issues/active/f0758/f0758.md:48 | .trackers/z-nile/issues/active/f0758/check.sh:56 | z-nile/app/live.js:2970 |
| f0758:AC1: tributary drill-down opens from card header or Details button with existing purpose, rafts, loose tickets, cross-trib deps, no overflow or clipping, and preserved filter links | .trackers/z-nile/issues/active/f0758/f0758.md:82 | .trackers/z-nile/issues/active/f0758/check.sh:56 | z-nile/app/live.js:2833 |
| f0758:AC2: raft and ticket drill-down shows Problem/Solution/Theme, metadata, dependencies, and untruncated clickable reverse unblocks | .trackers/z-nile/issues/active/f0758/f0758.md:84 | .trackers/z-nile/issues/active/f0758/check.sh:58 | z-nile/app/live.js:2821 |
| f0758:AC3: Back button at the top restores originating tributary list and saved scrollTop across single-hop and multi-hop drill-downs and resets cleanly on close, Escape, or direct river clicks | .trackers/z-nile/issues/active/f0758/f0758.md:85 | .trackers/z-nile/issues/active/f0758/check.sh:60 | z-nile/app/live.js:3782 |
| f0758:AC4: /api/item/<id> serves raft ## Theme as optional theme field without changing /api/units or /api/themes | .trackers/z-nile/issues/active/f0758/f0758.md:86 | .trackers/z-nile/issues/active/f0758/check.sh:62 | z-nile/go/internal/trackerindex/itemview.go:114 |
| f0758:AC5: gold-e tokens, zero purple, zero DOM measurement, zero storage, and existing app suites pass on z-nile/app | .trackers/z-nile/issues/active/f0758/f0758.md:87 | .trackers/z-nile/issues/active/f0758/check.sh:64 | z-nile/app/index.html:335 |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | f0758:P1, f0758:S1, f0758:AC1, f0758:AC5 |
| z-nile/app/live.js | f0758:P1, f0758:S1, f0758:AC1, f0758:AC2, f0758:AC3, f0758:AC5 |
| z-nile/go/internal/trackerindex/itemview.go | f0758:S1, f0758:AC2, f0758:AC4 |
| z-nile/go/internal/trackerindex/parity_test.go | f0758:AC4 |
| z-nile/tests/tooling/app-live.node.js | f0758:AC1, f0758:AC2, f0758:AC3, f0758:AC5 |
