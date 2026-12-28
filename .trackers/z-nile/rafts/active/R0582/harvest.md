# Harvest: R0582

- final-review-001 F1 (erred zz-execute): one-off: capture-phase mouseleave listener matched descendant elements via closest() instead of guarding e.target !== card; fixed with regression test in app-live.node.js.
- final-review-001 F2 (erred zz-execute, upstream z-design): one-off: capture-phase scroll listener watched only .gv-river and not scrollable .gp-actions-drawer; fixed with scroll redraw, drawer bounds clip, and regression test in app-live.node.js.
