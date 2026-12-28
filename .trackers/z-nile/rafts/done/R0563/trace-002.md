# Trace: R0563

Commit: b0b5be7d795991cc5f01cdb4657d4eb97f63c0c2

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0815:P1: `tributaries.toml` currently allows only `name` and `purpose`, and ticket frontmatter has no `assignees` key, so God View / Grand Plan (`f0745`) cannot show tributary deadlines, POC, or assignees. | .trackers/z-nile/issues/active/f0815/f0815.md:42 | .trackers/z-nile/issues/active/f0815/check.sh:70 | z-nile/go/internal/trackerfmt/ownership.go:19 |
| f0815:S1: Add optional `deadline`, `poc`, and `assignees` keys to `tributaries.toml` parsing (`z-nile/go/internal/cmd/query/tributaries.go`), optional `assignees` to ticket frontmatter parsing, and expose them cleanly through `trackerindex` and existing live API facts (`/api/themes`, `/api/units`, `/api/item/<id>`). | .trackers/z-nile/issues/active/f0815/f0815.md:95 | .trackers/z-nile/issues/active/f0815/check.sh:72 | z-nile/go/internal/cmd/query/tributaries.go:34 |
| f0815:AC1: `tributaries.toml` accepts optional `deadline`, `poc`, and `assignees` while rejecting unknown keys, wrong types, invalid dates, blank `poc`, and empty or duplicate `assignees`. | .trackers/z-nile/issues/active/f0815/f0815.md:86 | .trackers/z-nile/issues/active/f0815/check.sh:70 | z-nile/go/internal/cmd/query/tributaries.go:85 |
| f0815:AC2: ticket frontmatter accepts optional `assignees` (omitted, empty, or bracketed list) while `zn audit` rejects unbracketed, empty, unterminated, control-char, or duplicate entries. | .trackers/z-nile/issues/active/f0815/f0815.md:89 | .trackers/z-nile/issues/active/f0815/check.sh:71 | z-nile/go/internal/cmd/audit/audit.go:409 |
| f0815:AC3: `trackerindex` exposes tributary `deadline`, `poc`, and `assignees` on `ThemesJSON` and ticket `assignees` on `UnitsJSON` and `ItemJSON` (including `member_items`) with `omitempty` and safe invalid-field dropping. | .trackers/z-nile/issues/active/f0815/f0815.md:90 | .trackers/z-nile/issues/active/f0815/check.sh:72 | z-nile/go/internal/trackerindex/webviews.go:578 |
| f0815:AC4: `zn board` writes ownership fields into `themes.json` and `units.json` and `web.Handler` serves and sanitizes `/api/themes` and `/api/units`. | .trackers/z-nile/issues/active/f0815/f0815.md:92 | .trackers/z-nile/issues/active/f0815/check.sh:73 | z-nile/go/internal/web/themes.go:116 |
| f0815:AC5: `gofmt`, `go vet`, `sigguard`, touched package unit tests, and `internal/modtest` pass with no `.luau` files under `acceptance/`. | .trackers/z-nile/issues/active/f0815/f0815.md:454 | .trackers/z-nile/issues/active/f0815/check.sh:74 | z-nile/go/internal/trackerfmt/ownership_test.go:9 |
| f0815:AC6: none | .trackers/z-nile/issues/active/f0815/f0815.md:456 | .trackers/z-nile/issues/active/f0815/check.sh:74 | z-nile/go/internal/trackerfmt/ownership.go:19 |
| f0815:AC7: none | .trackers/z-nile/issues/active/f0815/f0815.md:459 | .trackers/z-nile/issues/active/f0815/check.sh:74 | z-nile/go/internal/trackerfmt/ownership.go:19 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/audit/audit.go | f0815:AC2, f0815:S1 |
| z-nile/go/internal/cmd/audit/audit_test.go | f0815:AC2, f0815:AC5 |
| z-nile/go/internal/cmd/board/board_test.go | f0815:AC4, f0815:AC5 |
| z-nile/go/internal/cmd/board/collect.go | f0815:AC4, f0815:S1 |
| z-nile/go/internal/cmd/board/model.go | f0815:AC4, f0815:S1 |
| z-nile/go/internal/cmd/livefacts/approvalfacts.go | f0815:AC4, f0815:S1 |
| z-nile/go/internal/cmd/livefacts/livefacts_test.go | f0815:AC4, f0815:AC5 |
| z-nile/go/internal/cmd/livefacts/model.go | f0815:AC4, f0815:S1 |
| z-nile/go/internal/cmd/livefacts/themefacts.go | f0815:AC4, f0815:S1 |
| z-nile/go/internal/cmd/livefacts/unitsfacts.go | f0815:AC4, f0815:S1 |
| z-nile/go/internal/cmd/query/list_test.go | f0815:AC1, f0815:AC5 |
| z-nile/go/internal/cmd/query/tributaries.go | f0815:AC1, f0815:P1, f0815:S1 |
| z-nile/go/internal/cmd/query/tributaryfacts.go | f0815:AC1, f0815:AC4, f0815:S1 |
| z-nile/go/internal/cmd/query/tributaryfacts_test.go | f0815:AC1, f0815:AC5 |
| z-nile/go/internal/trackerfmt/ownership.go | f0815:AC1, f0815:AC2, f0815:AC3, f0815:AC4, f0815:P1, f0815:S1 |
| z-nile/go/internal/trackerfmt/ownership_test.go | f0815:AC1, f0815:AC2, f0815:AC5 |
| z-nile/go/internal/trackerindex/index.go | f0815:AC3, f0815:S1 |
| z-nile/go/internal/trackerindex/itemview.go | f0815:AC3, f0815:S1 |
| z-nile/go/internal/trackerindex/parse.go | f0815:AC3, f0815:S1 |
| z-nile/go/internal/trackerindex/trackerindex_test.go | f0815:AC3, f0815:AC5 |
| z-nile/go/internal/trackerindex/types.go | f0815:AC3, f0815:S1 |
| z-nile/go/internal/trackerindex/webviews.go | f0815:AC3, f0815:S1 |
| z-nile/go/internal/web/themes.go | f0815:AC4, f0815:S1 |
| z-nile/go/internal/web/themes_test.go | f0815:AC4, f0815:AC5 |
| z-nile/go/internal/web/units.go | f0815:AC4, f0815:S1 |
| z-nile/go/internal/web/units_test.go | f0815:AC4, f0815:AC5 |
