# decisions

## D1 | design | 2026-12-31 | Publish PDI mutations via scratch clone and publish.PublishCommit
- Trigger: choice
- Choice: Run zn pdi new/promote/close inside a throwaway scratch clone under .cache/.tmp/ and publish the resulting <P-id>.md atomically onto origin/main via publish.PublishCommit with ValidatePDIDoc.
- Alternatives: Add --owner-* flags to zn pdi subcommands, or write PDI files directly in livecmd bypassing zn pdi.
- Pros: Keeps zn pdi CLI subcommands and <root>/pdis/PNNNN/ format 100% unchanged (Non-goal 1), keeps the main checkout clean, and reuses publish.PublishCommit CAS retries and fail-closed guards.
- Cons: Spawns one short-lived scratch clone per owner PDI write mutation.
- Ref: none

## D2 | design | 2026-12-31 | Index PDIs in trackerindex.Snapshot via internal/pdi
- Trigger: choice
- Choice: Scan <root>/pdis/PNNNN/{PNNNN.md,report.md} during trackerindex tree walks using internal/pdi.ParseDoc and ValidateReport, pre-encoding JSON + gzip + weak ETag in RAM while keeping PDIs out of Snapshot.Items.
- Alternatives: Shell out to zn pdi list on every GET /api/pdis, or write a separate pdis.json disk cache.
- Pros: One reader per format (zz-arch Rule 5), zero extra git processes per request, instant 304/gzip responses, and strict backlog exclusion for /api/units and zn list.
- Cons: Adds PDI tree entries to Snapshot memory proportional to the number of PDIs.
- Ref: none
