# Trace: R0404

Commit: 0f34fa3082c5c7dd146953471ab132c437c87602

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0712:P1: Operators using God View cannot inspect all six lifecycle rungs per tributary with orthogonal ELK routing, traverse cross-tributary dependencies via round-trip portals/lines, triage deduplicated questions/rulings/blocking items with transitive unblocks counts, or read full unclipped item details from a single interactive control center. | .trackers/z-nile/issues/active/f0712/f0712.md:21 | .trackers/z-nile/issues/active/f0712/check.sh:54 | z-nile/app/live.js:1702 |
| f0712:S1: Update God View (`f0712`) under explicit human approval (`approval:` escalated to require human approval) with: (1) a per-tributary partitioned layered `DOWN` orthogonal layout using vendored `elk.bundled.js` configured with `LAYER_SWEEP` crossing minimization across 6 shared horizontal rungs (Recently Done with Related/All and Hide/Show toggles, Running, Blocking, Blocked, Future, Backlog), uniform hanging-tab rung headers flush inside tributary walls, strict tributary containment, and zero dangling endpoints; (2) cross-tributary Teleport Placeholders and Linkbacks (outbound below source, inbound above target, clickable round-trip jump that adjusts conflicting filters, preserved under active filters, with a Cross: Portals / Cross: Lines toggle), fixed-size `userSpaceOnUse` SVG arrowheads, and visible removable active-filter pills above the river; (3) enriched `/api/units` (`design_stage`, `has_questions`, `has_open_human`, `open_human`) backing a docked Approvals & Questions Outbox with deduplicated Questions & Open Rulings, Blocking, and Opportunistic groups and transitive unblocks counts; and (4) read-only `GET /api/item/<id>` (weak-ETag `304` caching, raft `member_items`, 64 KiB cap) backing a live 5-tab Item Sidepane (Summary, Design, Tests, Reviews, Diff) with `/api/units` fallback and full unclipped Problem, Non-goals, Solution, Design, Acceptance criteria, Test plan, `check.sh`, acceptance specs, reviews/refutes/guesses/open rulings, `approval.md`, and `rework.md`. | .trackers/z-nile/issues/active/f0712/f0712.md:27 | .trackers/z-nile/issues/active/f0712/check.sh:57 | z-nile/go/internal/web/item.go:11 |
| f0712:AC1: 6-rung classifier separates Future and Backlog, keeps 5-tier helper compatible, supports Done Related/All/Hide toggles, and runs per-tributary ELK layered DOWN orthogonal layout with zero dangling endpoints | .trackers/z-nile/issues/active/f0712/f0712.md:45 | .trackers/z-nile/issues/active/f0712/check.sh:54 | z-nile/app/live.js:1702 |
| f0712:AC2: cross-tributary Teleport Placeholders and Linkbacks render below source/above target with round-trip jump, Cross: Portals/Lines toggle, userSpaceOnUse arrowhead, and removable filter pills | .trackers/z-nile/issues/active/f0712/f0712.md:63 | .trackers/z-nile/issues/active/f0712/check.sh:55 | z-nile/app/live.js:3434 |
| f0712:AC3: enriched /api/units emits validated design_stage/has_questions/has_open_human/open_human with weak-ETag 304 and Outbox deduplicates Questions & Open Rulings, Blocking, and Opportunistic groups | .trackers/z-nile/issues/active/f0712/f0712.md:72 | .trackers/z-nile/issues/active/f0712/check.sh:56 | z-nile/go/internal/web/units.go:48 |
| f0712:AC4: read-only GET /api/item/<id> enforces guards, returns full unclipped sections/specs/reviews/refutes/guesses/open_human/approval/rework/member_items capped at 64 KiB, and issues weak ETags | .trackers/z-nile/issues/active/f0712/f0712.md:82 | .trackers/z-nile/issues/active/f0712/check.sh:57 | z-nile/go/internal/trackerindex/itemview.go:15 |
| f0712:AC5: live 5-tab Item Sidepane fetches /api/item/<id> with full unclipped sections, switches all 5 tabs, keeps mock slots mounted, and falls back to /api/units | .trackers/z-nile/issues/active/f0712/f0712.md:94 | .trackers/z-nile/issues/active/f0712/check.sh:58 | z-nile/app/live.js:2641 |
| f0712:AC6: app tooling checks, f0483/f0630/f0703 promoted tests, and z-nile/go hygiene and affected Go tests pass with zero overrides | .trackers/z-nile/issues/active/f0712/f0712.md:206 | .trackers/z-nile/issues/active/f0712/check.sh:59 | z-nile/go/internal/web/web.go:198 |
| f0712:AC7: none | .trackers/z-nile/issues/active/f0712/f0712.md:209 | .trackers/z-nile/issues/active/f0712/check.sh:59 | z-nile/app/index.html:154 |
| f0712:AC8: OC1: Open God View in a real browser (`./zn app`), visually confirm hanging-tab rung headers, orthogonal routing readability, portal round-trip navigation, light/dark themes, and 5-tab Sidepane scrolling. | .trackers/z-nile/issues/active/f0712/f0712.md:212 | .trackers/z-nile/issues/active/f0712/check.sh:54 | z-nile/app/live.js:1702 |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | f0712:AC1, f0712:AC2, f0712:AC5 |
| z-nile/app/live.js | f0712:P1, f0712:S1, f0712:AC1, f0712:AC2, f0712:AC3, f0712:AC5 |
| z-nile/go/internal/cmd/board/collect.go | f0712:AC3 |
| z-nile/go/internal/cmd/livefacts/livefacts_test.go | f0712:AC3, f0712:AC6 |
| z-nile/go/internal/cmd/livefacts/model.go | f0712:AC3 |
| z-nile/go/internal/cmd/livefacts/unitsfacts.go | f0712:AC3 |
| z-nile/go/internal/livecmd/busindex.go | f0712:AC4 |
| z-nile/go/internal/trackerindex/index.go | f0712:AC3, f0712:AC4 |
| z-nile/go/internal/trackerindex/itemview.go | f0712:S1, f0712:AC4 |
| z-nile/go/internal/trackerindex/parity_test.go | f0712:AC3, f0712:AC4, f0712:AC6 |
| z-nile/go/internal/trackerindex/types.go | f0712:AC3 |
| z-nile/go/internal/trackerindex/webviews.go | f0712:AC3 |
| z-nile/go/internal/web/approvals.go | f0712:AC4 |
| z-nile/go/internal/web/approvals_scoped_test.go | f0712:AC6 |
| z-nile/go/internal/web/approvals_test.go | f0712:AC6 |
| z-nile/go/internal/web/etag.go | f0712:AC3, f0712:AC4 |
| z-nile/go/internal/web/item.go | f0712:S1, f0712:AC4 |
| z-nile/go/internal/web/item_test.go | f0712:AC4, f0712:AC6 |
| z-nile/go/internal/web/units.go | f0712:AC3 |
| z-nile/go/internal/web/units_test.go | f0712:AC3, f0712:AC6 |
| z-nile/go/internal/web/web.go | f0712:AC4, f0712:AC6 |
