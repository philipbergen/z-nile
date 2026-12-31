# Harvest: R0617

- final-review-001 F1 (erred zz-test, upstream z-design): one-off: boundary test omissions (near-bottom unclamped `ty`, `Lines: Bus` with open sidepane, and prototype-level `getBoundingClientRect` across `paintPlan(true)` DOM replacements) specific to `d0862`'s overlay test harness.
- final-review-001 F2 (erred z-design): one-off: design listed `paintPlanDrawers()` alongside `paintSidepaneOnly()` even though `paintPlan()` already calls `updateActionsOverlay()` immediately after `paintPlanDrawers()`.
