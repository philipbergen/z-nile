# harvest
- design-review-001 F1 (erred z-design, upstream z-idea): one-off: f0871 narrowed three captured outcomes into Non-goals attributing two to f0878 without a user Scope decision or owning tickets; resolved by owner Option A, f0884, and f0885.
- design-review-001 F2 (erred z-design): one-off: initial StatsJSONFast projection omitted done-item review/guess/rework/fixes counters and busSpend, bypassed h.StatsPath needed by f0875/f0879, and omitted viewsRaw from /api/stats ETag.
- design-review-001 F3 (erred z-design): one-off: lock-free Invalidate design omitted clearing withdrawnFailedSHA under withdrawnMu, left !wasInvalidated and rebuildInFlight lock scope implicit in Get, and omitted RebuildErrors on Stats.
- design-review-001 F4 (erred z-design): one-off: background rebuild swapped snapPtr without emitting an SSE index:ready wakeup (coordinated with live.Core.DataSeq and busSyncer to prevent rebuild loops).
- design-review-001 F5 (erred z-design): one-off: omitted explainer.html before starting design review round 1.
- design-review-001 F6 (erred zz-test, upstream z-design): one-off: TestF0871AC3 warmed the index first and never drove a concurrent burst against an absent (snap == nil) index.
- design-review-001 F7 (erred zz-arch, upstream z-design): one-off: warm SnapshotFast ran redundant concurrent ComputeRefsSig and worktree stat sweeps across simultaneous HTTP GETs without single-flight coalescing.
- review-001 F1 (erred zz-execute, upstream z-design): one-off: build-time guess G2 changed f0871's contract hash without refreshing explainer.html before zn finish.
- review-001 F2 (erred zz-execute): one-off: runBackgroundRebuild cleared rebuildPending after an unlocked currentFastKey probe instead of before it.
