# decisions

## D1 | design | 2026-12-31 | Add FastIndexProvider alongside existing IndexProvider
- Trigger: choice
- Choice: Keep existing 3-return synchronous methods on trackerindex.Index and web.IndexProvider unchanged; add *Fast() methods and optional web.FastIndexProvider interface.
- Alternatives: Change IndexProvider and UnitsJSON/ItemJSON/ExplainerHTML return signatures in place.
- Pros: Zero overrides (f0745, f0758, f0815, f0843 and web test stubs stay green); all six znlive HTTP GET handlers route through lock-free FastIndexProvider.
- Cons: Adds six companion *Fast methods and a second narrow interface.
- Ref: none

## D2 | design | 2026-12-31 | Pre-load done-item explainer.html in Snapshot RAM
- Trigger: choice
- Choice: Include explainer.html in shouldReadItemFile for done items (~2.15 MB total) so ExplainerHTMLFast serves done explainers purely from RAM with 0 git subprocesses.
- Alternatives: Lazy git cat-file --batch on /explainer/<id> for done items or a separate LRU blob cache.
- Pros: Guarantees 0 git subprocesses on /explainer/<id> for every item (open and done) with minimal code and ~2.15 MB RAM.
- Cons: Snapshot RAM increases by ~2.15 MB.
- Ref: none

## D3 | design | 2026-12-31 | Return HTTP 503 with Retry-After on cold-start /explainer/<id>
- Trigger: choice
- Choice: Return HTTP 503 Service Unavailable with Retry-After: 1, X-Zn-Index-State: absent, and strict no-script CSP when no snapshot has published yet.
- Alternatives: Return 404 Not Found on cold start.
- Pros: Signals transient cold-start warming instead of a false missing-page 404 while returning in <100 ms.
- Cons: Clients must treat 503 on /explainer/<id> as transient.
- Ref: none

## D4 | design | 2026-12-31 | Hybrid h.StatsPath raw-JSON splice with StatsJSONFast fallback on /api/stats
- Trigger: choice
- Choice: Compute complete done-item numeric stats counters (dropping ~21.5 MB raw done review text) and open busSpend in StatsJSONFast(), and in web/stats.go splice (ModTime, Size)-memoized h.StatsPath raw JSON when its commit matches the snapshot while hashing (chosenFactsDigest, viewsRaw) into the HTTP ETag.
- Alternatives: Replace h.StatsPath completely with StatsJSONFast(), or drop /api/stats from FastIndexProvider.
- Pros: Preserves events.jsonl, zn stats --refresh, and prepared siblings f0875/f0879 (escapes/trust/outcomes/leadtime/bottlenecks) verbatim while still serving <100 ms fresh/stale/absent responses and invalidating ETag on POST /api/stats/views.
- Cons: Adds a small (ModTime, Size) file cache on web.Handler.
- Ref: none

## D5 | design | 2026-12-31 | Exclude index:ready pokes from live.Core.DataSeq for loop-free SSE convergence
- Trigger: choice
- Choice: Track dataSeq (Core.DataSeq()) excluding poke/index:ready, have trackerindex read DataSeq() into IndexKey.LiveSeq, emit poke/index:ready after unlocking idx.mu on background rebuild or withdrawn-stub updates, and skip busSyncer.Invalidate() on poke/index:ready.
- Alternatives: Emit a normal poke inside idx.mu and mutate next.Key.LiveSeq, or rely on client-side polling timers.
- Pros: Open browser tabs converge immediately from stale/absent to fresh with zero post-poke race window, zero rebuild loops, and zero changes to Core.Seq().
- Cons: Adds one 6-line read-only method DataSeq() on live.Core.
- Ref: none

## D6 | design | 2026-12-31 | Single-flight fastKeyCoalesced without wall-clock TTL
- Trigger: choice
- Choice: Short-circuit invalidated/rebuildInFlight in SnapshotFast() and coalesce concurrent in-flight currentFastKey(snap) probes for the same Snapshot under an independent fastKeyMu with zero TTL.
- Alternatives: Run currentFastKey redundantly per HTTP GET, or cache fastKey for a 250 ms wall-clock TTL.
- Pros: Collapses 6-way browser bursts into 1 filesystem probe (0 while rebuilding/invalidated) while preserving deterministic immediate staleness detection on back-to-back commits without Invalidate().
- Cons: Sequential warm GETs still run one fast filesystem stat sweep per request.
- Ref: none

## D7 | implementation | 2027-01-01 | Wrap acceptance stats-views.json fixture in version-1 SavedViewsDoc
- Trigger: guess
- Choice: Wrap the fixture array in version-1 SavedViewsDoc in acceptance/f0871_test.go
- Alternatives: Weaken stats.ParseViews to accept unversioned JSON arrays
- Pros: Preserves strict version-1 schema validation in production and keeps AC4 invariant intact
- Cons: Modifies one fixture line under acceptance/ requiring final-review Acceptance audit
- Ref: G2
