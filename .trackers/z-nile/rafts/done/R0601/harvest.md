# R0601 harvest

- questions.md Q1 (erred z-design): one-off: c0866 acceptance spec summed gctrace post-GC heap floor across GC cycles (multiplying GOGC=100 floor by cycle count) instead of asserting real gcPeak and wall-time bounds; owner ruled Q1-A and filed follow-up chore c0867
- questions.md Q2 (erred z-design): one-off: cold tracker-history.json RSS (900.1 MB) lives in spendutil.HistoryRead outside c0866 Touched modules; owner ruled Q2-A and deferred it plus warm 13.87s->10s wall to follow-up chore c0868
- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: approve.reader.listSubtree keyed subPath-prefixed paths only by tree OID instead of {oid, subPath}; fixed with composite key and strings.CutPrefix in folderAt
- final-review-001 F2 (erred zz-test, upstream zz-execute): one-off: missing unit test assertions for collectAcceptanceSummary, loadUnitWithReady, and gitx packedRefsCache invalidation; added focused unit tests
- final-review-001 F3 (erred none): one-off: deduplicated git cat-file --batch streaming loop into guardutil.streamCatFileBatch and reused r.registryAt(originMain) in originActiveRafts
