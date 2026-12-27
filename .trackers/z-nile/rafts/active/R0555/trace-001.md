# Trace: R0555

Commit: 56951f43fd4d9e1196497d10f9c1a230523928c8

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0811:P1: `zn done` lands directly onto `main` without closing the raft's open draft pull requests or superseded draft pull requests pointing at the same member issues, leaving them open after issues move to `done/`. | .trackers/z-nile/issues/active/c0811/c0811.md:105 | .trackers/z-nile/issues/active/c0811/check.sh:38 | z-nile/go/internal/cmd/done/done.go:1479 |
| c0811:P2: `zn close` closes a tracker issue without closing open draft pull requests whose head branch or title names that issue. | .trackers/z-nile/issues/active/c0811/c0811.md:105 | .trackers/z-nile/issues/active/c0811/check.sh:39 | z-nile/go/internal/cmd/closecmd/closecmd.go:230 |
| c0811:P3: `zn stop` leaves draft pull requests open unconditionally, so re-readied rafts accumulate duplicate open draft pull requests until their issues land or close. | .trackers/z-nile/issues/active/c0811/c0811.md:29 | .trackers/z-nile/issues/active/c0811/check.sh:40 | z-nile/go/internal/cmd/deliveryutil/prclose.go:74 |
| c0811:S1: Add a shared best-effort Go helper that finds open draft pull requests matching a raft's `<R-id>/...` layer branches or member `<issue-id>`s (excluding any still-active unrelated raft) and closes them via `gh pr close <num> --comment "<reason>"`. | .trackers/z-nile/issues/active/c0811/c0811.md:64 | .trackers/z-nile/issues/active/c0811/check.sh:40 | z-nile/go/internal/cmd/deliveryutil/prclose.go:203 |
| c0811:S2: After `zn done` succeeds, invoke the helper to close open draft pull requests for the landed raft's layer branches and any superseded older draft pull requests targeting the newly-`done` member issues. | .trackers/z-nile/issues/active/c0811/c0811.md:129 | .trackers/z-nile/issues/active/c0811/check.sh:38 | z-nile/go/internal/cmd/done/done.go:1479 |
| c0811:S3: After `zn close` succeeds, invoke the helper to close open draft pull requests whose head branch matches `RNNNN/<n>/<issue>` (when no other open member remains in that raft) or names the closed issue. | .trackers/z-nile/issues/active/c0811/c0811.md:129 | .trackers/z-nile/issues/active/c0811/check.sh:39 | z-nile/go/internal/cmd/closecmd/closecmd.go:230 |
| c0811:AC1: `zn done` closes open draft PRs for the landed raft's layer branches and superseded draft PRs targeting newly-`done` member issues (skipping still-active unrelated rafts, unlanded `--through` layers, and non-draft PRs), never deletes branches, and emits a warning without failing or rolling back when `gh` fails. | .trackers/z-nile/issues/active/c0811/c0811.md:105 | .trackers/z-nile/issues/active/c0811/check.sh:38 | z-nile/go/internal/cmd/deliveryutil/prclose.go:203 |
| c0811:AC2: `zn close` closes open draft PRs whose head branch matches `RNNNN/<n>/<issue>` (only when no other open member remains in that raft) or whose head branch/title names the closed issue (skipping non-draft PRs and token-boundary non-matches), never deletes branches, makes zero `gh` calls on `--carry`, and emits a warning without failing when `gh` fails. | .trackers/z-nile/issues/active/c0811/c0811.md:105 | .trackers/z-nile/issues/active/c0811/check.sh:39 | z-nile/go/internal/cmd/deliveryutil/prclose.go:246 |
| c0811:AC3: `zn stop` leaves draft PRs open, and `internal/cmd/deliveryutil`, `internal/cmd/done`, and `internal/cmd/closecmd` pass `gofmt -l`, `go vet`, `sigguard`, and `go test`. | .trackers/z-nile/issues/active/c0811/c0811.md:118 | .trackers/z-nile/issues/active/c0811/check.sh:40 | z-nile/go/internal/cmd/deliveryutil/prclose_test.go:17 |
| c0811:AC4: none | .trackers/z-nile/issues/active/c0811/c0811.md:194 | .trackers/z-nile/issues/active/c0811/check.sh:40 | z-nile/go/internal/cmd/deliveryutil/prclose.go:1 |
| c0811:AC5: none | .trackers/z-nile/issues/active/c0811/c0811.md:197 | .trackers/z-nile/issues/active/c0811/check.sh:40 | z-nile/go/internal/cmd/deliveryutil/prclose.go:1 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/closecmd/closecmd.go | c0811:P2, c0811:S3, c0811:AC2 |
| z-nile/go/internal/cmd/deliveryutil/prclose.go | c0811:P1, c0811:P2, c0811:P3, c0811:S1, c0811:S2, c0811:S3, c0811:AC1, c0811:AC2 |
| z-nile/go/internal/cmd/deliveryutil/prclose_test.go | c0811:S1, c0811:AC1, c0811:AC2, c0811:AC3 |
| z-nile/go/internal/cmd/done/done.go | c0811:P1, c0811:S2, c0811:AC1 |
