# decisions

## D1 | design | 2027-01-02 | Prerequisite chore c0894 for promoted spec overrides
- Trigger: guess
- Choice: Split promoted spec narrowing into prerequisite chore c0894 with depends_on: [c0894]
- Alternatives: Edit promoted specs inside f0891's feature raft (forbidden by sequestration); or leave Overrides: none (breaks watch-net on f0661, c0494, c0500)
- Pros: Keeps main green and respects promoted-spec sequestration while unblocking f0891 cleanly
- Cons: Adds one small prerequisite chore that must land before f0891 is readied
- Ref: G1

## D2 | design | 2027-01-02 | Preserve explicit --prefer exact matching
- Trigger: guess
- Choice: Apply ModelTierRank >= comparison when prefer is empty and retain exact matching when --prefer is explicitly set
- Alternatives: Apply tier-rank >= even when --prefer is set (breaks f0802 work_prefer_test.go same-tier mismatch wait)
- Pros: Preserves f0802's explicit --prefer opt-in contract without needing an extra override chore
- Cons: Sessions using explicit --prefer on a same-tier model still wait for the preferred model
- Ref: G2
