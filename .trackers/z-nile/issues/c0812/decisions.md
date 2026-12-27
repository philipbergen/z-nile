# decisions

## D1 | design | 2026-12-27 | Fix callers with h.all() instead of changing elOf()
- Trigger: choice
- Choice: Fix the callers in f0630/godview.test.mjs, f0703/tributary-tiers.test.mjs, and f0712/godview-elk.test.mjs using h.all(...).length > 0 and h.all(...)[0]
- Alternatives: Change elOf() to return null in app-page-harness.js and f0630/page-harness.mjs
- Pros: Matches c0812 capture and c0782 digest-override rules; zero blast radius on f0578-f0588/f0630 promoted tests
- Cons: elOf() remains truthy for future tests that forget it returns an empty stub
- Ref: none

## D2 | design | 2026-12-27 | Use h.all(...)[0] on fallback jump selector
- Trigger: choice
- Choice: Use h.all(...)[0] on both portal and column jump selectors
- Alternatives: Replace only the first h.elOf() branch as in R0551
- Pros: Fails closed with 'cross-tributary jump link to f0041 exists' when neither link exists instead of passing EMPTY to h.click()
- Cons: None; strictly clearer and matches the first branch
- Ref: none
