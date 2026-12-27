# decisions

## D1 | design | 2026-12-26 | Keep warm gold-e theme tokens instead of slate #0f172a/#f8fafc
- Trigger: guess
- Choice: Keep the existing gold-e tokens in z-nile/app/index.html (:root light #f8f7f4/#ffffff and dark #241f1b/#2c2723), referencing only var(--token) in .gv-*/.gp-* CSS with zero purple.
- Alternatives: Switch :root/[data-theme=dark] to Tailwind slate #0f172a/#f8fafc; add a second slate theme toggle beside light/dark.
- Pros: Honors taste.md ('philip-bergen.com colour scheme'), matches .cache/grand-plan-mockup.html, passes f0630/colours.test.mjs and f0482/app-owner-ui.node.js WCAG contrast checks with zero extra scope.
- Cons: Differs from the literal #0f172a/#f8fafc parenthetical in the capture text until the owner approves G2.
- Ref: G2

## D2 | design | 2026-12-26 | Sequence on approved chore c0780 (R0495) and derive last_run client-side
- Trigger: guess
- Choice: Add c0780 to depends_on and Overrides:, and compute each tributary's last_run client-side as max(unit.since) with 0 fallback and lexical tie-break.
- Alternatives: Add last_run to /api/units in Go; file a second narrowing chore; order Most Recent alphabetically.
- Pros: Keeps z-nile/go/internal/web/ untouched per Non-goals, reuses the already-approved c0780 narrowing PR so main stays green, and keeps deterministic recency ordering.
- Cons: f0755 waits for R0495/c0780 to merge before zn ready f0755 can proceed; units lacking since fall back to 0.
- Ref: G3

## D3 | design | 2026-12-26 | Default layout to grand-plan while keeping Columns/ELK render helpers and cross-trib jump links
- Trigger: assumption
- Choice: Set GV.layout default to 'grand-plan' (data-layout-mode=grand-plan, data-grid-cols=1..3), compute node xUpTribs/xDownTribs from all open cross-trib deps, and keep pure columns/elk helpers and all 13 god.* slots intact.
- Alternatives: Delete columns/elk rendering code and compute xUpTribs/xDownTribs only from visible model.edges.
- Pros: Keeps pure 5-tier/6-rung classifiers and f0703/f0712 compatibility intact, and keeps cross-tributary jump links clickable even under single-tributary filters (satisfying f0712 AC2).
- Cons: Retains dormant columns/elk code paths inside live.js.
- Ref: none
