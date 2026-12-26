# decisions

## D1 | design | 2026-12-26 | Depend on active chore c0780 instead of closed c0576
- Trigger: guess
- Choice: Drop closed c0576, add active c0780 (R0495) to depends_on, and list Overrides: z-nile/tests/acceptance/f0630/godview.test.mjs (c0780).
- Alternatives: Keep c0576 (already closed); file a duplicate narrowing chore; leave God View slots mocked (cuts 2026-12-15 scope).
- Pros: Reuses the existing active narrowing chore c0780, keeps main green before and after f0562, and preserves full God View scope.
- Cons: f0562 waits for R0495 (c0780) to land before ./zn ready f0562 accepts it.
- Ref: G5

## D2 | design | 2026-12-26 | Delete both God View mock blocks and sanitize SVGs in both Go and JS
- Trigger: guess
- Choice: Delete <script data-mock="god.outbox-staged"> and <script data-mock="god.sidepane-explainer"> from z-nile/app/index.html, register both live at install in live.js, and enforce matching strict SVG allowlist sanitizers in Go and JS.
- Alternatives: Leave index.html untouched (fails app-surfaces.node.js and violates 2026-12-15 scope); render explainer.html raw in a sandboxed iframe (weaker offline CSP/script isolation).
- Pros: Matches 2026-12-15 Scope decision and f0578 surface registry gate; defense in depth prevents script execution, event handlers, and external fetches.
- Cons: Maintains a small matching tag/attribute allowlist in both Go and JS.
- Ref: G6

## D3 | design | 2026-12-26 | Report staged auto-land outcome via ApproveResp and trailing JSON
- Trigger: guess
- Choice: Extend ApproveResp with landed (bool) and optional raft, parsed from approve --owner-apply final stdout JSON; exit 3 (HTTP 409) on explainer failure before write; exit 1 (HTTP 422) after refreshing facts on post-push done failure.
- Alternatives: Omit landed from ApproveResp (UI cannot distinguish auto-land from approval-only); return 200 on post-push done failure (swallows landing error).
- Pros: Follows --owner-answer stdout JSON convention and lets the UI confirm landing explicitly without hiding failures.
- Cons: Adds two additive fields to ApproveResp.
- Ref: G3

## D4 | design | 2026-12-26 | Mirror explainer and staged fields in trackerindex hot path
- Trigger: choice
- Choice: Populate explainer and active-raft staged in both livefacts (approvals.json) and trackerindex (encodeApprovalsView), sharing pure internal/explainer and internal/stageproof packages.
- Alternatives: Only update livefacts (warm unscoped GET /api/approvals served from trackerindex RAM would omit both fields).
- Pros: Consistent /api/approvals payload across both disk fallback and warm RAM index with zero internal/cmd imports in trackerindex.
- Cons: Touches trackerindex types/parse/webviews alongside livefacts.
- Ref: none
