# decisions

## D1 | design | 2026-12-26 | Serve local board through live daemon for authenticated Talk launch
- Trigger: guess
- Choice: Serve .cache/board.html at GET /board via zn app --owner --board so board.html uses X-Zn-Token without weakening same-origin checks
- Alternatives: Custom OS URL scheme; Origin: null bypass; copy-only on local board
- Pros: Preserves f0482 X-Zn-Token and same-origin invariants with zero tokens on disk
- Cons: One-click launch on the standalone board requires opening it through ./zn app --owner --board
- Ref: G5

## D2 | design | 2026-12-26 | Isolate repository prose in 0600 context pack and pass fixed prompt in argv
- Trigger: guess
- Choice: Write assembled context pack (0600) in 0700 <state>/talk with untrusted-data fences and pass only a fixed prompt template plus validated address and path in argv
- Alternatives: Inline ticket prose in CLI argv; pass prose through .command shell script
- Pros: Zero untrusted prose in argv or shell scripts while giving full first-turn context for all 8 item kinds
- Cons: Adds one small temporary markdown file per talk invocation
- Ref: G6

## D3 | design | 2026-12-26 | Replace god.sidepane-talk mock and gate ready behind pre-code for f0630 narrowing chore
- Trigger: guess
- Choice: Delete <script data-mock="god.sidepane-talk"> in index.html, register liveSurface("god.sidepane-talk") at install, raise approval: to pre-code, and flag the c0746-style narrowing chore for f0630/godview.test.mjs:601-611
- Alternatives: Keep god.sidepane-talk mock block; edit promoted godview.test.mjs inside f0432
- Pros: Keeps all captured God View scope and app-surfaces.node.js green while preventing premature execution before the promoted spec is narrowed
- Cons: Requires one small chore PR (mirroring c0746) before readying f0432
- Ref: G8

## D4 | design | 2026-12-26 | Reuse postOwnerJSON and sibling .talk-bar controls across God View
- Trigger: guess
- Choice: Call postOwnerJSON("/api/talk") directly with 429 handling and render sibling .talk-bar controls outside links/buttons in river, Sidepane, Outbox, and beside god.stats
- Alternatives: Add a new OWNER_POSTS map; nest Talk buttons inside clickable node links; replace f0446 god.stats mock
- Pros: Matches landed God View DOM, avoids nested interactive elements, keeps f0482 read-only/401 invariants and f0446's mock untouched
- Cons: Stats Pane trigger sits beside [data-slot="god.stats"] rather than inside f0446's block
- Ref: G9

## D5 | implementation | 2026-12-26 | Minimal acceptance harness adaptations (G10-G13)
- Trigger: guess
- Choice: Adapt acceptance/talk-ui.test.mjs:243 and acceptance/talk_web_test.go:{210,274,305} without altering any acceptance invariant
- Alternatives: Stop and file a separate chore to fix the harness bugs before continuing
- Pros: Unblocks AC3 and AC4 verification immediately while keeping all acceptance invariants intact and audited via Acceptance audit in final review
- Cons: Requires final reviewer Acceptance audit line covering the diff against origin/main
- Ref: G10, G11, G12, G13
