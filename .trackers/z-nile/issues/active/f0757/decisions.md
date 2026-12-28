# decisions

## D1 | design | 2026-12-27 | Isolate DOM measurement to updateActionsOverlay
- Trigger: choice
- Choice: Allow getBoundingClientRect solely inside updateActionsOverlay() and narrow the 4 promoted bans via prerequisite chore c0822 (Q1 Option A).
- Alternatives: Static coordinate math without measurement; duplicate CSS-only connectors
- Pros: Pixel-accurate connectors into variable-height CSS Grid tributary cards while keeping layout code measurement-free and auditable by one balanced-brace check.
- Cons: Requires prerequisite chore c0822 and updating z-nile/tests/tooling/app-live.node.js:74.
- Ref: G1

## D2 | design | 2026-12-27 | Derive Landing rows solely from real f0562 staged.md data
- Trigger: choice
- Choice: Depend on f0562 and emit Landing rows only for rafts carrying real raft.staged in state staged, stale, or invalid (Q2 Option A).
- Alternatives: Synthesize placeholder Landing rows; hide Landings filter until f0562 lands
- Pros: Zero fake data, real Approve & land 1-click flow via POST /api/approve for single-ticket staged-ready rafts.
- Cons: Waits on f0562 (R0559) before f0757 can be readied.
- Ref: none

## D3 | design | 2026-12-27 | Restore Hover/Bus toggle and 18px 45-degree stubs for left drawer only
- Trigger: choice
- Choice: Default to Lines: Hover with Lines: Bus toggle and fixed 18px 45-degree stubs entering target tributary top-left corners, excluding right-sidebar lines (Q3 Option B).
- Alternatives: Always-on straight lines without toggle; restore right-sidebar lines too
- Pros: Matches owner-approved mockup geometry for the left drawer while avoiding right-sidebar visual clutter and keeping Non-goals respected.
- Cons: Slightly more overlay geometry than straight lines.
- Ref: none

## D4 | implementation | 2026-12-28 | Nest measureSvgOverlayLines inside updateActionsOverlay
- Trigger: choice
- Choice: Nest function measureSvgOverlayLines inside function updateActionsOverlay() in z-nile/app/live.js
- Alternatives: Edit app-live.node.js and promoted checks to rename measureSvgOverlayLines to updateActionsOverlay
- Pros: Satisfies both c0822 (measureSvgOverlayLines) and f0757 (updateActionsOverlay) DOM-measurement guards without touching any promoted check
- Cons: One extra nested function wrapper inside updateActionsOverlay
- Ref: none
