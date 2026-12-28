# decisions

## D1 | design | 2026-12-28 | Match GV_PLACEMENTS declaration structurally and require exactly one match
- Trigger: choice
- Choice: Replace the two literal 4-element string matches in band_order_narrow_test.go with one gvPlacementsDeclRe regex helper that fails closed unless len(locs) == 1.
- Alternatives: Literal 5-element string match; silently skip replacement when absent.
- Pros: Passes on both 5-band main and 6-band f0745 without locking GV_PLACEMENTS contents; fails closed before Node runs if the declaration vanishes or duplicates.
- Cons: Still expects the declaration form const GV_PLACEMENTS = Object.freeze([...]);.
- Ref: none

## D2 | design | 2026-12-28 | Synthesize a 5-band Grand Plan block inside TestAC2 negative subtest
- Trigger: choice
- Choice: Reuse replaceGrandPlanBlock and stubSixBandBody in the 5-band wrong R.god.PLACEMENTS subtest so f0755 AC1 always runs its 5-band branch.
- Alternatives: Drop the 5-band negative subtest once f0745 lands; guard the subtest on !hasReadyBand.
- Pros: Keeps the 5-band negative invariant active on both pre-f0745 and post-f0745 main with zero new helpers.
- Cons: Adds 6 inline lines to that subtest in band_order_narrow_test.go.
- Ref: none
