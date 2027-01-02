# Trace: R0619

Commit: 329e3af98a976b562f1789cf68fcf73f99a41523

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0871:P1: Lock-free SWR trackerindex, warm disk snapshot, pre-gzipped ETag responses, and 5-minute clean main auto-pull | .trackers/z-nile/issues/active/f0871/f0871.md:23-24, .trackers/z-nile/issues/active/f0871/f0871.md:42-83 | .trackers/z-nile/issues/active/f0871/check.sh:99-103 | z-nile/go/internal/trackerindex/index.go:250-356, z-nile/go/internal/web/web.go:67-75, z-nile/go/internal/livecmd/busindex.go:30-70 |
| f0871:AC1: While an index rebuild is held at a barrier, all six loopback HTTP GET endpoints (`/api/units`, `/api/themes`, `/api/approvals`, `/api/item/<id>`, `/explainer/<id>`, `/api/stats`) return HTTP 200 (and 304 with matching `If-None-Match`) with `X-Zn-Index-State: stale` in under 100 ms with zero git subprocesses during those GETs, then converge to `X-Zn-Index-State: fresh` with updated data and new ETags (including `/explainer/<id>` for a `done` issue from RAM) after the barrier releases. | .trackers/z-nile/issues/active/f0871/f0871.md:46-81 | .trackers/z-nile/issues/active/f0871/check.sh:99 | z-nile/go/internal/trackerindex/index.go:250-269, z-nile/go/internal/trackerindex/itemview.go:70-80, z-nile/go/internal/trackerindex/statsview.go:288-297, z-nile/go/internal/web/stats.go:243-286 |
| f0871:AC2: On a cold `Index` with no published snapshot yet and the first rebuild held at a barrier, all six loopback HTTP GET endpoints return immediately in under 100 ms with `X-Zn-Index-State: absent` (HTTP 200 `state: "absent"` for JSON routes, HTTP 503 with `Retry-After: 1` and strict CSP for `/explainer/<id>`) without waiting for the rebuild, then serve `X-Zn-Index-State: fresh` after the barrier releases. | .trackers/z-nile/issues/active/f0871/f0871.md:54, .trackers/z-nile/issues/active/f0871/f0871.md:78-81 | .trackers/z-nile/issues/active/f0871/check.sh:100 | z-nile/go/internal/trackerindex/index.go:252-257, z-nile/go/internal/web/units.go:227-235, z-nile/go/internal/web/themes.go:145-153, z-nile/go/internal/web/approvals.go:339-347, z-nile/go/internal/web/item.go:30-42, z-nile/go/internal/web/item.go:84-96, z-nile/go/internal/web/stats.go:249-258 |
| f0871:AC3: Concurrent requests seeing a stale or absent snapshot coalesce into at most one in-flight background rebuild per `Index` instance, a new commit arriving mid-rebuild triggers a follow-up pass so the snapshot converges, and `Index.Close()` cancels a blocked background rebuild cleanly without leaking goroutines. | .trackers/z-nile/issues/active/f0871/f0871.md:58-63 | .trackers/z-nile/issues/active/f0871/check.sh:101 | z-nile/go/internal/trackerindex/index.go:108-127, z-nile/go/internal/trackerindex/index.go:271-356 |
| f0871:AC4: On a warm fresh index, all six loopback HTTP GET endpoints return HTTP 200 (and 304 on `If-None-Match`) with `X-Zn-Index-State: fresh`, zero git subprocesses, valid JSON/HTML payloads (with `/api/stats` excluding raft records and preserving saved views), and all existing Host/Origin/Sec-Fetch-Site/405/404/CSP security guards enforced. | .trackers/z-nile/issues/active/f0871/f0871.md:64-83 | .trackers/z-nile/issues/active/f0871/check.sh:102 | z-nile/go/internal/trackerindex/webviews.go:39-105, z-nile/go/internal/trackerindex/itemview.go:34-45, z-nile/go/internal/trackerindex/statsview.go:99-192, z-nile/go/internal/web/stats.go:243-286 |
| f0871:AC5: `gofmt -l` is empty and `go vet` + `go test -race` pass on `internal/live`, `internal/trackerfmt`, `internal/trackerindex`, `internal/web`, and `internal/livecmd`. | .trackers/z-nile/issues/active/f0871/f0871.md:85-115, .trackers/z-nile/issues/active/f0871/f0871.md:186-189 | .trackers/z-nile/issues/active/f0871/check.sh:103 | z-nile/go/internal/live/core.go:139-148, z-nile/go/internal/trackerfmt/spend.go:436-464, z-nile/go/internal/trackerindex/swr_test.go:48-480, z-nile/go/internal/web/swr_test.go:93-238, z-nile/go/internal/livecmd/busindex_test.go:385-447 |
| f0871:AC6: none | .trackers/z-nile/issues/active/f0871/f0871.md:201-202 | .trackers/z-nile/issues/active/f0871/check.sh:105 | z-nile/go/internal/trackerindex/index.go:250 |
| f0871:AC7: none | .trackers/z-nile/issues/active/f0871/f0871.md:204-205 | .trackers/z-nile/issues/active/f0871/check.sh:105 | z-nile/go/internal/trackerindex/index.go:250 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/live/core.go | f0871:P1, f0871:AC1, f0871:AC3, f0871:AC5 |
| z-nile/go/internal/livecmd/busindex.go | f0871:P1, f0871:AC1, f0871:AC2, f0871:AC3, f0871:AC4, f0871:AC5 |
| z-nile/go/internal/livecmd/busindex_test.go | f0871:AC3, f0871:AC5 |
| z-nile/go/internal/trackerfmt/spend.go | f0871:P1, f0871:AC4, f0871:AC5 |
| z-nile/go/internal/trackerindex/index.go | f0871:P1, f0871:AC1, f0871:AC2, f0871:AC3, f0871:AC4, f0871:AC5, f0871:AC6, f0871:AC7 |
| z-nile/go/internal/trackerindex/itemview.go | f0871:P1, f0871:AC1, f0871:AC2, f0871:AC4 |
| z-nile/go/internal/trackerindex/statsview.go | f0871:P1, f0871:AC1, f0871:AC2, f0871:AC4 |
| z-nile/go/internal/trackerindex/swr_test.go | f0871:AC1, f0871:AC2, f0871:AC3, f0871:AC4, f0871:AC5 |
| z-nile/go/internal/trackerindex/types.go | f0871:P1, f0871:AC1, f0871:AC2, f0871:AC3, f0871:AC4, f0871:AC5 |
| z-nile/go/internal/trackerindex/webviews.go | f0871:P1, f0871:AC1, f0871:AC2, f0871:AC4 |
| z-nile/go/internal/web/approvals.go | f0871:P1, f0871:AC1, f0871:AC2, f0871:AC4 |
| z-nile/go/internal/web/item.go | f0871:P1, f0871:AC1, f0871:AC2, f0871:AC4 |
| z-nile/go/internal/web/stats.go | f0871:P1, f0871:AC1, f0871:AC2, f0871:AC4 |
| z-nile/go/internal/web/swr_test.go | f0871:AC1, f0871:AC2, f0871:AC4, f0871:AC5 |
| z-nile/go/internal/web/themes.go | f0871:P1, f0871:AC1, f0871:AC2, f0871:AC4 |
| z-nile/go/internal/web/units.go | f0871:P1, f0871:AC1, f0871:AC2, f0871:AC4 |
| z-nile/go/internal/web/web.go | f0871:P1, f0871:AC1, f0871:AC2, f0871:AC4 |
