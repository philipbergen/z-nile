---
title: A recommended guard reduces out-of-range input, it does not collapse it
when: both
tags: [review, guard, seed, range]
check: Does the guard this finding recommends map out-of-range inputs to one constant, where the code it feeds already has a reduction that would keep them apart?
---
When a review recommends a guard for out-of-range input, it names the reduction the downstream code already uses, not a cut-off to a constant.

**Why:** R0144, 2026-11-30: final-review-001 F3 recommended that `TwoPlayer.new` count a seed of 2^53 or more as 0. The author did exactly that, and round 2 (F1) found that every large seed now gave the match of seed 0, while solo's `Classic.new` kept those seeds apart. The fix was one shared helper (`Classic.seedOf`) that both use. The recommendation cost a second fix, a re-finish and a trace refresh after the review had settled.

**How to apply:** before writing a recommended fix, read how the code the value is passed to already normalises it, and recommend calling that. Ask whether two inputs the downstream code tells apart would become the same after the guard.
