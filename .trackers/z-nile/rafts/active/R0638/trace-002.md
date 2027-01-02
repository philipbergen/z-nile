# Trace: R0638

Commit: 2d7e3f40ae3db86968bcc88bef542b35ef5d58b4

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0885:P1: Pre-compress and serve gzip HTTP responses with Accept-Encoding negotiation, Vary: Accept-Encoding, and distinct plain vs gzip weak ETags across znlive's six UI GET endpoints (/api/units, /api/themes, /api/approvals, /api/item/<id>, /explainer/<id>, /api/stats) (split from f0871 per owner Option A, depends on f0871). | .trackers/z-nile/issues/active/f0885/f0885.md:39-67 | .trackers/z-nile/issues/active/f0885/check.sh:99-101 | z-nile/go/internal/trackerindex/gzip.go:35-59, z-nile/go/internal/web/etag.go:94-172, z-nile/go/internal/web/stats.go:258-333, z-nile/go/internal/livecmd/busindex.go:35-72 |
| f0885:AC1: Across all six loopback HTTP GET endpoints (`/api/units`, `/api/themes`, `/api/approvals`, `/api/item/<id>`, `/explainer/<id>`, `/api/stats`), requests with `Accept-Encoding: gzip` (including weighted lists like `br, gzip;q=0.8` and `x-gzip`) return HTTP 200 with `Content-Encoding: gzip`, `Vary: Accept-Encoding`, a valid gzip payload decompressing byte-for-byte to the plain body, and a weak gzip ETag, while requests without `Accept-Encoding` or with `Accept-Encoding: gzip;q=0` return HTTP 200 uncompressed with no `Content-Encoding`, `Vary: Accept-Encoding`, and a strictly distinct weak plain ETag. | .trackers/z-nile/issues/active/f0885/f0885.md:42-56 | .trackers/z-nile/issues/active/f0885/check.sh:99 | z-nile/go/internal/web/etag.go:58-254, z-nile/go/internal/trackerindex/gzip.go:19-59, z-nile/go/internal/web/units.go:227-240, z-nile/go/internal/web/themes.go:145-158, z-nile/go/internal/web/approvals.go:339-352, z-nile/go/internal/web/item.go:22-55, z-nile/go/internal/web/item.go:102-126, z-nile/go/internal/web/stats.go:258-333 |
| f0885:AC2: Across all six loopback HTTP GET endpoints, matching `If-None-Match` returns HTTP 304 Not Modified with an empty body, `Vary: Accept-Encoding`, and the matching representation's weak ETag; cross-encoding `If-None-Match` (plain ETag with `Accept-Encoding: gzip`, or gzip ETag without gzip) returns HTTP 200 with the requested encoding; and `POST /api/stats/views` immediately invalidates both plain and gzip `/api/stats` ETags. | .trackers/z-nile/issues/active/f0885/f0885.md:49-64 | .trackers/z-nile/issues/active/f0885/check.sh:100 | z-nile/go/internal/web/etag.go:134-221, z-nile/go/internal/web/stats.go:280-328, z-nile/go/internal/web/stats.go:424-428, z-nile/go/internal/trackerindex/index.go:2803-2820, z-nile/go/internal/trackerindex/statsview.go:294-301 |
| f0885:AC3: After warming all six endpoints on a `Snapshot`, subsequent plain 200, gzip 200, and 304 `If-None-Match` cache-hit requests incur zero additional view encodes and zero additional gzip compressions (`idx.Stats().ViewEncodes`, `idx.Stats().GzipEncodes`, and `h.StatsCacheStats()` deltas are 0), and a snapshot refresh re-encodes and re-gzips once with fresh distinct plain and gzip weak ETags. | .trackers/z-nile/issues/active/f0885/f0885.md:57-67 | .trackers/z-nile/issues/active/f0885/check.sh:101 | z-nile/go/internal/trackerindex/webviews.go:47-184, z-nile/go/internal/trackerindex/itemview.go:41-79, z-nile/go/internal/trackerindex/itemview.go:111-149, z-nile/go/internal/trackerindex/index.go:151-152, z-nile/go/internal/web/web.go:131-140, z-nile/go/internal/web/stats.go:282-327 |
| f0885:AC4: `gofmt -l` is empty and `go vet` + `go test -race` pass on `internal/trackerindex`, `internal/web`, and `internal/livecmd`. | .trackers/z-nile/issues/active/f0885/f0885.md:175 | .trackers/z-nile/issues/active/f0885/check.sh:102 | z-nile/go/internal/trackerindex/gzip_test.go:34-334, z-nile/go/internal/web/gzip_test.go:31-390, z-nile/go/internal/livecmd/busindex_test.go:408-450 |
| f0885:AC5: none | .trackers/z-nile/issues/active/f0885/f0885.md:177-178 | .trackers/z-nile/issues/active/f0885/check.sh:99 TestF0885AC1_GzipNegotiationAndVaryHeaders | z-nile/go/internal/web/etag.go:161 |
| f0885:AC6: none | .trackers/z-nile/issues/active/f0885/f0885.md:180-181 | .trackers/z-nile/issues/active/f0885/check.sh:99 TestF0885AC1_GzipNegotiationAndVaryHeaders | z-nile/go/internal/web/etag.go:161 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/livecmd/busindex.go | f0885:P1, f0885:AC1, f0885:AC2, f0885:AC3 |
| z-nile/go/internal/livecmd/busindex_test.go | f0885:AC3, f0885:AC4 |
| z-nile/go/internal/trackerindex/gzip.go | f0885:P1, f0885:AC1, f0885:AC2, f0885:AC3 |
| z-nile/go/internal/trackerindex/gzip_test.go | f0885:AC1, f0885:AC2, f0885:AC3, f0885:AC4 |
| z-nile/go/internal/trackerindex/index.go | f0885:AC2, f0885:AC3 |
| z-nile/go/internal/trackerindex/itemview.go | f0885:P1, f0885:AC1, f0885:AC2, f0885:AC3 |
| z-nile/go/internal/trackerindex/statsview.go | f0885:AC2, f0885:AC3 |
| z-nile/go/internal/trackerindex/swr_test.go | f0885:AC4 |
| z-nile/go/internal/trackerindex/types.go | f0885:P1, f0885:AC3 |
| z-nile/go/internal/trackerindex/webviews.go | f0885:P1, f0885:AC1, f0885:AC2, f0885:AC3 |
| z-nile/go/internal/web/approvals.go | f0885:P1, f0885:AC1, f0885:AC2, f0885:AC3 |
| z-nile/go/internal/web/etag.go | f0885:P1, f0885:AC1, f0885:AC2, f0885:AC3 |
| z-nile/go/internal/web/gzip_test.go | f0885:AC1, f0885:AC2, f0885:AC3, f0885:AC4 |
| z-nile/go/internal/web/item.go | f0885:P1, f0885:AC1, f0885:AC2, f0885:AC3 |
| z-nile/go/internal/web/stats.go | f0885:P1, f0885:AC1, f0885:AC2, f0885:AC3 |
| z-nile/go/internal/web/stats_test.go | f0885:AC2, f0885:AC4 |
| z-nile/go/internal/web/themes.go | f0885:P1, f0885:AC1, f0885:AC2, f0885:AC3 |
| z-nile/go/internal/web/units.go | f0885:P1, f0885:AC1, f0885:AC2, f0885:AC3 |
| z-nile/go/internal/web/units_test.go | f0885:AC1, f0885:AC4 |
| z-nile/go/internal/web/web.go | f0885:P1, f0885:AC1, f0885:AC2, f0885:AC3 |
