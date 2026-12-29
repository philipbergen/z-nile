# Trace: R0589

Commit: ecc7151e5e127ca05ef4c53498c3173d3d68d2b1

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0848:P1: trackerindex blocks /api/units, /api/themes, and live status on full-history withdrawn git log scan | .trackers/z-nile/issues/active/d0848/d0848.md:58 | .trackers/z-nile/issues/active/d0848/check.sh:89 | z-nile/go/internal/trackerindex/index.go:1676 |
| d0848:AC1: `/api/units`, `/api/themes`, and `znlive status` respond promptly without blocking while withdrawn `git log` runs | .trackers/z-nile/issues/active/d0848/d0848.md:58 | .trackers/z-nile/issues/active/d0848/check.sh:89 | z-nile/go/internal/trackerindex/index.go:108 |
| d0848:AC2: withdrawn stubs converge after the background scan finishes with unchanged schema and new ETag, and stay cached during a later deletion advance | .trackers/z-nile/issues/active/d0848/d0848.md:78 | .trackers/z-nile/issues/active/d0848/check.sh:90 | z-nile/go/internal/trackerindex/index.go:1596 |
| d0848:AC3: `znlive` cancels an in-flight blocked withdrawn scan and exits promptly on `SIGINT` | .trackers/z-nile/issues/active/d0848/d0848.md:85 | .trackers/z-nile/issues/active/d0848/check.sh:91 | z-nile/go/internal/livecmd/serve.go:185 |
| d0848:AC4: none | .trackers/z-nile/issues/active/d0848/d0848.md:174 | .trackers/z-nile/issues/active/d0848/check.sh:89 | z-nile/go/internal/trackerindex/index.go:1676 |
| d0848:AC5: OC1: Against a live `znlive` serving the canonical checkout after a `zn ready` / `zn done` deletion commit, `/api/units`, `/api/themes`, and `zn live status` return promptly and the Grand Plan UI loads without "Units index is absent" or "Themes facts unavailable". | .trackers/z-nile/issues/active/d0848/d0848.md:178 | .trackers/z-nile/issues/active/d0848/check.sh:89 | z-nile/go/internal/livecmd/serve.go:183 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/livecmd/serve.go | d0848:P1, d0848:AC1, d0848:AC3, d0848:AC5 |
| z-nile/go/internal/trackerindex/index.go | d0848:P1, d0848:AC1, d0848:AC2, d0848:AC3, d0848:AC5 |
| z-nile/go/internal/trackerindex/types.go | d0848:P1, d0848:AC1, d0848:AC2, d0848:AC3 |
| z-nile/go/internal/trackerindex/withdrawn_test.go | d0848:P1, d0848:AC1, d0848:AC2, d0848:AC3 |
