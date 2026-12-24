# Trace: R0414

Commit: b49fd4b735ab8a86055df13e5161c743b818fd5e

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0587:P1: main's gate fails two specs because c0571's check.sh names a spec path that does not exist from z-nile's home, and `./zn ready` writes its claim to origin/main without running the checkpaths lint, so a design already on main with a bad path can still be readied into it. | .trackers/z-nile/issues/active/d0587/d0587.md:46 | .trackers/z-nile/issues/active/d0587/check.sh:64 | z-nile/go/internal/cmd/ready/ready.go:129 |
| d0587:S1: Fix c0571's check.sh so it names only paths that exist from its home, so both specs pass on main again, and make `./zn check-design` (run before a prep merges) and `./zn ready` refuse any check.sh the checkpaths lint rejects, naming the bad path. | .trackers/z-nile/issues/active/d0587/d0587.md:43 | .trackers/z-nile/issues/active/d0587/check.sh:63 | z-nile/go/internal/cmd/deliveryutil/checkpaths.go:2271 |
| d0587:AC1: ./zn check-design refuses a check.sh with a missing or non-home-relative path (issue, staged issue, and raft) naming the bad path, and passes when valid | .trackers/z-nile/issues/active/d0587/d0587.md:83 | .trackers/z-nile/issues/active/d0587/check.sh:63 | z-nile/go/cmd/zn/wave_a3.go:92 |
| d0587:AC2: ./zn ready refuses a check.sh with a missing or non-home-relative path (single-issue and raft paths) naming the bad path without advancing origin/main, and readies valid items | .trackers/z-nile/issues/active/d0587/d0587.md:89 | .trackers/z-nile/issues/active/d0587/check.sh:64 | z-nile/go/internal/cmd/ready/ready.go:458 |
| d0587:AC3: ./zn status <id> prepared refuses a check.sh with a missing or non-home-relative path (worktree and staged) naming the bad path without stamping prepared, and succeeds when valid | .trackers/z-nile/issues/active/d0587/d0587.md:99 | .trackers/z-nile/issues/active/d0587/check.sh:65 | z-nile/go/internal/cmd/status/status.go:631 |
| d0587:AC4: Go hygiene passes (gofmt, vet, sigguard, and touched package unit tests) | .trackers/z-nile/issues/active/d0587/d0587.md:182 | .trackers/z-nile/issues/active/d0587/check.sh:66 | z-nile/go/internal/cmd/ready/ready_test.go:191 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/wave_a3.go | d0587:S1, d0587:AC1 |
| z-nile/go/internal/cmd/checkdesign/checkdesign.go | d0587:AC1 |
| z-nile/go/internal/cmd/deliveryutil/checkpaths.go | d0587:P1, d0587:S1, d0587:AC1, d0587:AC2, d0587:AC3 |
| z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go | d0587:AC1, d0587:AC2, d0587:AC4 |
| z-nile/go/internal/cmd/ready/ready.go | d0587:P1, d0587:S1, d0587:AC2 |
| z-nile/go/internal/cmd/ready/ready_test.go | d0587:AC2, d0587:AC4 |
| z-nile/go/internal/cmd/status/status.go | d0587:AC3 |
| z-nile/go/internal/cmd/status/status_test.go | d0587:AC3, d0587:AC4 |
