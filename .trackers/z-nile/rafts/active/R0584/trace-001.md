# Trace: R0584

Commit: d67114fb9de8606641b6010202b320c2f2d5fe56

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0843:P1: Link ticket explainer in UI, show complete ticket in side pane without ellipsis truncation, and allow expanding side pane to 60% width |  |  |  |
| f0843:AC1: GET /explainer/<id> serves ticket explainer.html with strict no-script CSP, security headers, ETag/304, and 404/405/403 guards |  |  |  |
| f0843:AC2: has_explainer is exposed on /api/units and /api/item/<id> (including done tickets and raft members) and renders a direct link only when present with no missing indicator |  |  |  |
| f0843:AC3: /api/item/<id> returns unclipped doc_sections for every top-level heading (ignoring fenced headings) and keeps specs[] 64 KiB cap per f0712 |  |  |  |
| f0843:AC4: Grand Plan item sidepane renders all doc_sections and full approval hash without ellipsis truncation or max-height clipping |  |  |  |
| f0843:AC5: sidepane header toggle switches data-expanded between default width and 60vw across views, survives tab switches and repaints, resets on close, and uses zero storage |  |  |  |
| f0843:AC6: existing app regression suites pass on z-nile/app |  |  |  |
| f0843:AC7: OC1: Open `./zn app`, click a ticket with `explainer.html`, click `Open explainer` to confirm it opens cleanly in a new tab, scroll the full ticket vertically with no `...` truncation, and click `Expand 60%` / `Default width` to verify the visual resize. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html |  |
| z-nile/app/live.js |  |
| z-nile/go/internal/livecmd/busindex.go |  |
| z-nile/go/internal/trackerindex/index.go |  |
| z-nile/go/internal/trackerindex/itemview.go |  |
| z-nile/go/internal/trackerindex/types.go |  |
| z-nile/go/internal/trackerindex/webviews.go |  |
| z-nile/go/internal/web/approvals.go |  |
| z-nile/go/internal/web/approvals_scoped_test.go |  |
| z-nile/go/internal/web/approvals_test.go |  |
| z-nile/go/internal/web/item.go |  |
| z-nile/go/internal/web/item_test.go |  |
| z-nile/go/internal/web/web.go |  |
