# decisions

## D1 | design | 2026-12-26 | Raft selection scopes to member tickets
- Trigger: guess
- Choice: Scope raft selection in god.stats to its member tickets ([cfd]NNNN) while preserving data-stats-scope=item:RNNNN and keeping rafts refused as measures/slices
- Alternatives: Exclude rafts from god.stats selection entirely; or expose raft as a slice
- Pros: Satisfies both the 2026-12-15 Grand Plan scope decision and f0630/godview.test.mjs without breaking the 2026-11-21 raft ruling
- Cons: Selecting an empty raft with no member ticket steps displays zero steps
- Ref: G5

## D2 | design | 2026-12-26 | Preserve c0433 column-12 work_profile in spend TSV
- Trigger: guess
- Choice: Preserve column index 12 as work_profile and append the 9 new optional telemetry columns at indices 13..21 across spendutil, trackerfmt, and deliveryutil
- Alternatives: Put work_profile at index 18 (old draft) breaking c0433 readers; or drop work_profile compatibility
- Pros: Zero breaking change to c0433's landed ProfileBufferHeader, UnionSpendTSV, metrics, and work_profile tests
- Cons: Touches trackerfmt/spend.go and deliveryutil/derivedspend.go alongside spendutil
- Ref: G6

## D3 | design | 2026-12-26 | Depend on c0780 for godview.test.mjs narrowing
- Trigger: guess
- Choice: Add c0780 to depends_on instead of duplicating its narrowing override inside f0446
- Alternatives: Override godview.test.mjs inside f0446 directly; or file a second narrowing chore
- Pros: Keeps f0446 at Overrides: none with zero merge conflicts against active R0495
- Cons: f0446 waits for R0495/c0780 to land before ready
- Ref: G7
