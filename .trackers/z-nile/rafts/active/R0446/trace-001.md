# Trace: R0446

Commit: f678c60fb4b277680dbf9deea4951d95939c43e0

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0759:P1: Restack finishParentOf falls back to forkSHA when a post-finish commit touches non-metadata files | .trackers/z-nile/issues/active/d0759/d0759.md:54 | .trackers/z-nile/issues/active/d0759/check.sh:60 | z-nile/go/internal/cmd/restack/restack.go:324 |
| d0759:AC1: finished layer above layer 1 with a hand-amended post-finish commit rebases only its own commits during multi-layer restack conflict and continue | .trackers/z-nile/issues/active/d0759/d0759.md:54 | .trackers/z-nile/issues/active/d0759/check.sh:60 | z-nile/go/internal/cmd/restack/restack.go:324 |
| d0759:AC2: unfinished layer above layer 1 without tracker: start preserves WIP commits before an exact-title commit and follow-up code during restack | .trackers/z-nile/issues/active/d0759/d0759.md:77 | .trackers/z-nile/issues/active/d0759/check.sh:61 | z-nile/go/internal/cmd/restack/restack.go:324 |
| d0759:AC3: gofmt, go vet, and Go tests pass for restack and d0759 acceptance | .trackers/z-nile/issues/active/d0759/d0759.md:162 | .trackers/z-nile/issues/active/d0759/check.sh:62 | z-nile/go/internal/cmd/restack/restack_test.go:441 |
| d0759:AC4: none | .trackers/z-nile/issues/active/d0759/d0759.md:178 | .trackers/z-nile/issues/active/d0759/check.sh:62 | z-nile/go/internal/cmd/restack/restack.go:324 |
| d0759:AC5: none | .trackers/z-nile/issues/active/d0759/d0759.md:181 | .trackers/z-nile/issues/active/d0759/check.sh:62 | z-nile/go/internal/cmd/restack/restack.go:324 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/restack/restack.go | d0759:P1, d0759:AC1, d0759:AC2, d0759:AC3 |
| z-nile/go/internal/cmd/restack/restack_test.go | d0759:P1, d0759:AC1, d0759:AC2, d0759:AC3 |
