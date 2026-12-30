# decisions

## D1 | idea | 2026-12-30 | Scope c0858 to full-tracker scan and RSS cost
- Trigger: choice
- Choice: Keep c0858 focused on sync --board-only and approve --dry-run tracker scan/memory cost; split concurrent sync coalescing and approve --wait prerequisite polling into separate tickets
- Alternatives: Bundle all three performance issues into one chore
- Pros: Single-concept ticket with falsifiable wall/RSS targets; matches idea-review-001 F4
- Cons: approve --wait spinning when zn explain is missing stays unfixed until separately ticketed
- Ref: none

## D2 | design | 2026-12-30 | Fix gitx nativeRepo/pack/replace caching before deduplicating tracker scans
- Trigger: assumption
- Choice: Cache stat-stamped nativeRepo on gitx.Reader and alternates/noReplaceRefs/packIdx handles on nativeRepo alongside single-pass store.Snapshot and spend/PathOverlaps/CheckSingleReady fixes
- Alternatives: Deduplicate .trackers/ directory walks only without touching gitx
- Pros: Addresses the profiled >85% root cause (96% of dryrun allocs, 30-37% syscall+regex CPU across all commands) while also eliminating redundant .trackers/ and statebus walks
- Cons: Wider touch list across gitx, store, query, board, approve, and work; requires careful fail-closed fileStamp invalidation and f0643 hygiene compliance
- Ref: none

## D3 | design | 2026-12-30 | Share store.Snapshot via context in board.RefreshMainCheckout
- Trigger: choice
- Choice: Attach an immutable store.Snapshot to ctx in board.RefreshMainCheckout so approve.RefreshAll reuses it without changing board.Deps.RefreshApprovals signature
- Alternatives: Add a new parameter to board.Deps.RefreshApprovals and update all callers/tests
- Pros: Preserves existing public Deps callback signature across board, sync, and tests while guaranteeing at most one .trackers/ scan
- Cons: Implicit context propagation must be documented and fall back cleanly to a fresh scan when absent
- Ref: none

## D4 | design | 2026-12-30 | Fix query.PathOverlaps string allocation and workread CheckSingleReady precomputed opts
- Trigger: choice
- Choice: Replace b+"/"/a+"/" in query.PathOverlaps with zero-alloc byte checks and pass EffectiveStatus/GroupedByKnown from work/workread.go matching hot.go
- Alternatives: Leave PathOverlaps and workread.go for a separate queue ticket
- Pros: Removes 1.05 GB of allocations in board.RefreshMainCheckout -> RefreshQueue and avoids per-issue overlay/raft scans in 4+8 lines
- Cons: Slightly extends the chore beyond board/approve packages into query/work
- Ref: none
