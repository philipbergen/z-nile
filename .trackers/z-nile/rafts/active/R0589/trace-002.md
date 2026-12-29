# Trace: R0589

Commit: bab67c26ba822a849c30e1b5bdf59b41636fcc2b

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0848:P1: trackerindex blocks /api/units, /api/themes, and live status on full-history withdrawn git log scan |  |  |  |
| d0848:AC1: `/api/units`, `/api/themes`, and `znlive status` respond promptly without blocking while withdrawn `git log` runs |  |  |  |
| d0848:AC2: withdrawn stubs converge after the background scan finishes with unchanged schema and new ETag, and stay cached during a later deletion advance |  |  |  |
| d0848:AC3: `znlive` cancels an in-flight blocked withdrawn scan and exits promptly on `SIGINT` |  |  |  |
| d0848:AC4: none |  |  |  |
| d0848:AC5: OC1: Against a live `znlive` serving the canonical checkout after a `zn ready` / `zn done` deletion commit, `/api/units`, `/api/themes`, and `zn live status` return promptly and the Grand Plan UI loads without "Units index is absent" or "Themes facts unavailable". |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/livecmd/serve.go |  |
| z-nile/go/internal/trackerindex/index.go |  |
| z-nile/go/internal/trackerindex/types.go |  |
| z-nile/go/internal/trackerindex/withdrawn_test.go |  |
