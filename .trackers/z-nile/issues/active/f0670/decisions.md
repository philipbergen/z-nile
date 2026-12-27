# decisions

## D1 | design | 2026-12-27 | AC1 budget: 140s full-suite floor vs 5-package 45s
- Trigger: choice
- Choice: Use gobudget --budget 140s on ./...
- Alternatives: Use gobudget --budget 45s on the five modified packages only
- Pros: Preserves AC1's full-suite regression check, covers ~135s main baseline with headroom after f0670 splits, and avoids failing on unmeasured cmd/zn solo variance before quiet-machine execution
- Cons: Remains coupled to unrelated future package additions on main until f0777 lands
- Ref: none

## D2 | design | 2026-12-27 | Fold 70b3ba81e1 test and allowlist deviations into design
- Trigger: assumption
- Choice: Add front_round3_test.go, proofcache_test.go, cachepaths.luau, and TestJudgePr PR #1 note to Design/Touched modules/Test plan
- Alternatives: Leave Touched modules at the earlier 18 paths and let z-code rediscover the deviations
- Pros: Matches the approved replay commit 70b3ba81e1 cleanly, keeps TestZnGuardsTwin/cache-paths green, and documents why serial Locate/Prepare tests keep t.Setenv
- Cons: Expands cachepaths.luau into Affected specs (only host/init.go allowlist lines change; disjoint from origin/main)
- Ref: none
