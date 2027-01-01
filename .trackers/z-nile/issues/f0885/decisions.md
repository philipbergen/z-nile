# decisions

## D1 | design | 2027-01-01 | Companion GzipIndexProvider interface instead of modifying IndexProvider
- Trigger: choice
- Choice: Add companion web.GzipIndexProvider alongside unchanged web.IndexProvider and web.FastIndexProvider
- Alternatives: Modify web.IndexProvider or web.FastIndexProvider in place to return PreEncodedResponse
- Pros: Zero overrides on promoted acceptance specs (f0446, f0712, f0745, f0758, f0815, f0843, f0871) and existing web stubs
- Cons: One small companion interface and forwarding methods in livecmd.webIndexAdapter
- Ref: none

## D2 | design | 2027-01-01 | Lazy per-Snapshot pre-gzip for views and per-id memoization for item/explainer
- Trigger: choice
- Choice: Pre-encode and pre-gzip units/themes/approvals once per Snapshot via sync.Once, and memoize item/<id> and explainer/<id> once per accessed id per Snapshot
- Alternatives: Eagerly pre-encode and pre-gzip every item and explainer on every Snapshot build
- Pros: CLI-only callers pay zero HTTP compression cost and unused done items consume zero gzip RAM while every HTTP cache hit still does zero encodes and zero gzips
- Cons: First HTTP request per Snapshot for a given view or item pays one encode+gzip
- Ref: none

## D3 | design | 2027-01-01 | Explicit cache invalidation on POST /api/stats/views
- Trigger: assumption
- Choice: Clear Handler stats-views and composed stats response cache under h.statsMu immediately after ReplaceFile succeeds in handleStatsViews
- Alternatives: Rely solely on (ModTime, Size) stat comparison of stats-views.json
- Pros: Guarantees immediate plain and gzip ETag invalidation even when rapid writes land within the same filesystem mtime tick with identical byte length
- Cons: Two extra pointer clears under h.statsMu on POST /api/stats/views
- Ref: none
