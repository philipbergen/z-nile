# decisions

## D1 | design | 2026-12-25 | Pass 2 smooth TF-IDF cosine centroid+purpose matcher
- Trigger: choice
- Choice: Score Pass 2 with smooth TF-IDF cosine similarity against each tributary's member centroid (direct and raft-inherited non-closed, non-retired issues) plus 0.25x unit-normalized name/purpose vector, with sorted-key dot product and 1e-12 tie tolerance.
- Alternatives: Keep raw keyword overlap; IDF-weight purpose tokens only; add a hard document-frequency cutoff.
- Pros: Raises real z-nile LOO accuracy from 22.5% (89/396) to 69.2% (274/396), eliminates the omarchy pile-up (211/396 -> 14/396 vs 16 actual), requires zero magic DF cutoff, and keeps cold-start tributaries unpenalized.
- Cons: Assignments depend on current corpus DF and assigned members, and cold-start projects fall back solely to purpose wording.
- Ref: none

## D2 | design | 2026-12-25 | Origin-anchored status overlay and rafting-window exclusion
- Trigger: choice
- Choice: Anchor refs/zn/state/status via one stateutil.OriginTreeWithBlobs call and stateutil.EffectiveStatusOverlayFor, and mark issues listed in any live non-retired non-done non-closed raft's issues: list as HasLiveRaft even when the issue's own raft: line is empty.
- Alternatives: Trust unanchored status overlay records; check only the issue document's own raft: field.
- Pros: Matches board and raft-plan (preventing stale preparing overlays from skewing selection/load) and avoids proposing tributaries for tickets already being grouped in a preparing raft such as R0413.
- Cons: Adds one git ls-tree origin/main call when the status overlay is non-empty and intentionally diverges from store.Tracker.Members during the rafting window.
- Ref: none

## D3 | design | 2026-12-25 | Restore meaningful outcome from capture with measurable proxies
- Trigger: assumption
- Choice: Restore the captured 'meaningful tributaries' outcome in Problem/Solution and pin it with two black-box acceptance cases (distinctive high-IDF terms beat a long generic purpose; member centroid beats unrelated purpose wording) plus the reproducible E1 corpus benchmark.
- Alternatives: Drop 'meaningful' without a Scope decision line; keep the old raw keyword matcher as an advisory preview.
- Pros: Honors the full captured scope without shrinking it and gives deterministic, checkable acceptance tests instead of subjective prose.
- Cons: Requires rebuilding Pass 2 from raw overlap to TF-IDF cosine similarity.
- Ref: none
