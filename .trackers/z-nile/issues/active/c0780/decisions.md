# decisions

## D1 | design | 2026-12-26 | Use existing data-layout-mode attribute for Grand Plan branching
- Trigger: choice
- Choice: Branch f0630 AC4, f0703 AC2-AC5, and f0712 AC1-AC2 on data-layout-mode="grand-plan" while keeping river/ELK checks verbatim
- Alternatives: Unconditionally weaken all layout assertions; or invent new class selectors like .gp-grid
- Pros: Preserves strict river/ELK checks until f0755 lands; reuses the existing data-layout-mode contract without inventing speculative DOM selectors
- Cons: Requires f0755 to emit data-layout-mode="grand-plan" (and optional data-grid-cols 1-3)
- Ref: none

## D2 | design | 2026-12-26 | Retarget AC12 mock-isolation mutant to god.bundling
- Trigger: choice
- Choice: Change godview.test.mjs AC12 m-iso mutant target from god.stats to god.bundling (f0565)
- Alternatives: Skip m-iso when god.stats is absent; or target another slot being replaced by f0562/f0566
- Pros: Keeps the mock-isolation negative check unconditionally active even after f0446 deletes the god.stats mock block
- Cons: Will need updating again only if f0565 later removes god.bundling
- Ref: none

## D3 | implementation | 2026-12-26 | Exclude data-not-live from narrowed live slot checks
- Trigger: choice
- Choice: Add !slot.querySelector('[data-not-live]') on all five narrowed live slots in f0630/godview.test.mjs
- Alternatives: Leave innerHTML.trim().length > 0 only
- Pros: Fails closed when fillSlots() falls back to MOCK.render()->notLive()
- Cons: Requires one extra selector check per narrowed live slot
- Ref: none

## D4 | implementation | 2026-12-26 | Adapt synthetic fixture in acceptance/godview_narrow_test.go
- Trigger: guess
- Choice: Add part:()=>innerHTML, substitute model.statsScope.key for god.stats, and remove unused money/prng KIT helpers in noStatsApp
- Alternatives: Escalate for a spec edit round
- Pros: Matches live.js register()/statsScope contracts and app-surfaces unused-kit check without changing any AC invariant or Overrides entry
- Cons: Modifies existing acceptance fixture (recorded as G1/G2 for final-review Acceptance audit)
- Ref: G1, G2
