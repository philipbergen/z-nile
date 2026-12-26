# decisions

## D1 | design | 2026-12-26 | Reconcile canonical DOM order with gold-e visual layout
- Trigger: choice
- Choice: Keep canonical DOM order (idea, before, changes, after, choices) and reorder visually using CSS Grid grid-template-areas with display: contents on .compare and .page:has(.compare.stacked)
- Alternatives: Reorder DOM and update z-nile/go/internal/explainer (violates Non-goals); keep old visual order with #changes between #before and #after (diverges from gold-e preview)
- Pros: Zero Go validator changes, preserves f0339 unchanged, matches gold-e preview and .compare.stacked toggle
- Cons: DOM order differs from visual order for #changes (mitigated because #changes holds no focusable controls and .toc matches visual order)
- Ref: none
