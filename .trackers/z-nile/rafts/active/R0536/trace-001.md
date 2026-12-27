# Trace: R0536

Commit: 720cf86c0abe1fa5ccd6c08260d870c7c5314e2d

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0805:P1: Pass empty baseRef to CheckRaftAcceptance in done.go when landing onto main so sync merges use merge-base | .trackers/z-nile/issues/active/d0805/d0805.md:37 | .trackers/z-nile/issues/active/d0805/check.sh:56 | z-nile/go/internal/cmd/done/done.go:349 |
| d0805:AC1: zn done uses merge-base for acceptance checks when landing onto main after a sync merge, while still refusing the raft's own check.sh edits | .trackers/z-nile/issues/active/d0805/d0805.md:50 | .trackers/z-nile/issues/active/d0805/check.sh:56 | z-nile/go/internal/cmd/done/done.go:349 |
| d0805:AC2: Go hygiene passes (gofmt, vet, sigguard, and ./internal/cmd/done tests) | .trackers/z-nile/issues/active/d0805/d0805.md:114 | .trackers/z-nile/issues/active/d0805/check.sh:57 | z-nile/go/internal/cmd/done/acceptance_audit_test.go:207 |
| d0805:AC3: none | .trackers/z-nile/issues/active/d0805/d0805.md:125 | .trackers/z-nile/issues/active/d0805/check.sh:56 | z-nile/go/internal/cmd/done/done.go:349 |
| d0805:AC4: none | .trackers/z-nile/issues/active/d0805/d0805.md:128 | .trackers/z-nile/issues/active/d0805/check.sh:56 | z-nile/go/internal/cmd/done/done.go:349 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/done/acceptance_audit_test.go | d0805:P1, d0805:AC1, d0805:AC2 |
| z-nile/go/internal/cmd/done/done.go | d0805:P1, d0805:AC1 |
