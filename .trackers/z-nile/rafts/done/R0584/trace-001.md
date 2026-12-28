# Trace: R0584

Commit: d67114fb9de8606641b6010202b320c2f2d5fe56

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0843:P1: Link ticket explainer in UI, show complete ticket in side pane without ellipsis truncation, and allow expanding side pane to 60% width | .trackers/z-nile/issues/active/f0843/f0843.md:51 | .trackers/z-nile/issues/active/f0843/check.sh:42 | z-nile/app/live.js:3668 |
| f0843:AC1: GET /explainer/<id> serves ticket explainer.html with strict no-script CSP, security headers, ETag/304, and 404/405/403 guards | .trackers/z-nile/issues/active/f0843/f0843.md:52 | .trackers/z-nile/issues/active/f0843/check.sh:42 | z-nile/go/internal/web/item.go:44 |
| f0843:AC2: has_explainer is exposed on /api/units and /api/item/<id> (including done tickets and raft members) and renders a direct link only when present with no missing indicator | .trackers/z-nile/issues/active/f0843/f0843.md:53 | .trackers/z-nile/issues/active/f0843/check.sh:44 | z-nile/go/internal/trackerindex/index.go:1016 |
| f0843:AC3: /api/item/<id> returns unclipped doc_sections for every top-level heading (ignoring fenced headings) and keeps specs[] 64 KiB cap per f0712 | .trackers/z-nile/issues/active/f0843/f0843.md:64 | .trackers/z-nile/issues/active/f0843/check.sh:46 | z-nile/go/internal/trackerindex/itemview.go:435 |
| f0843:AC4: Grand Plan item sidepane renders all doc_sections and full approval hash without ellipsis truncation or max-height clipping | .trackers/z-nile/issues/active/f0843/f0843.md:68 | .trackers/z-nile/issues/active/f0843/check.sh:48 | z-nile/app/live.js:4081 |
| f0843:AC5: sidepane header toggle switches data-expanded between default width and 60vw across views, survives tab switches and repaints, resets on close, and uses zero storage | .trackers/z-nile/issues/active/f0843/f0843.md:75 | .trackers/z-nile/issues/active/f0843/check.sh:50 | z-nile/app/index.html:306 |
| f0843:AC6: existing app regression suites pass on z-nile/app | .trackers/z-nile/issues/active/f0843/f0843.md:217 | .trackers/z-nile/issues/active/f0843/check.sh:52 | z-nile/go/internal/web/approvals_test.go:163 |
| f0843:AC7: OC1: Open `./zn app`, click a ticket with `explainer.html`, click `Open explainer` to confirm it opens cleanly in a new tab, scroll the full ticket vertically with no `...` truncation, and click `Expand 60%` / `Default width` to verify the visual resize. | .trackers/z-nile/issues/active/f0843/f0843.md:249 | .trackers/z-nile/issues/active/f0843/check.sh:42 (OC1 is an observed manual playtest; automated proxies verified by AC1/AC4/AC5 checks) | z-nile/app/live.js:3885 |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | f0843:P1, f0843:AC4, f0843:AC5, f0843:AC7 |
| z-nile/app/live.js | f0843:P1, f0843:AC2, f0843:AC4, f0843:AC5, f0843:AC6, f0843:AC7 |
| z-nile/go/internal/livecmd/busindex.go | f0843:P1, f0843:AC1 |
| z-nile/go/internal/trackerindex/index.go | f0843:P1, f0843:AC1, f0843:AC2 |
| z-nile/go/internal/trackerindex/itemview.go | f0843:P1, f0843:AC1, f0843:AC2, f0843:AC3 |
| z-nile/go/internal/trackerindex/types.go | f0843:P1, f0843:AC1, f0843:AC2 |
| z-nile/go/internal/trackerindex/webviews.go | f0843:P1, f0843:AC2 |
| z-nile/go/internal/web/approvals.go | f0843:P1, f0843:AC1, f0843:AC6 |
| z-nile/go/internal/web/approvals_scoped_test.go | f0843:AC1, f0843:AC6 |
| z-nile/go/internal/web/approvals_test.go | f0843:AC1, f0843:AC6 |
| z-nile/go/internal/web/item.go | f0843:P1, f0843:AC1 |
| z-nile/go/internal/web/item_test.go | f0843:AC1, f0843:AC6 |
| z-nile/go/internal/web/web.go | f0843:P1, f0843:AC1 |
