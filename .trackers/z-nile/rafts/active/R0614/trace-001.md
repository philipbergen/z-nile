# Trace: R0614

Commit: 83aca22cd2c2c442db985fb9355ce9f0d1797f37

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0881:P1: Prevent znlive trackerindex and read-only git status callers from acquiring worktree index.lock | .trackers/z-nile/issues/active/d0881/d0881.md:58-85 | .trackers/z-nile/issues/active/d0881/check.sh:49-52 | z-nile/go/internal/trackerindex/index.go:338-386, z-nile/go/internal/trackerindex/index.go:1731, z-nile/go/internal/trackerindex/index.go:3160-3179, z-nile/go/internal/cmd/worktree/worktree.go:136 |
| d0881:AC1: `trackerindex` `evalWorktreeStaged` passes `--no-optional-locks` before `status`, defaults `GIT_OPTIONAL_LOCKS=0` for read-only git calls without overriding explicit values, and never refreshes the linked worktree index. | .trackers/z-nile/issues/active/d0881/d0881.md:59-83 | .trackers/z-nile/issues/active/d0881/check.sh:49 | z-nile/go/internal/trackerindex/index.go:338-386, z-nile/go/internal/trackerindex/index.go:1731, z-nile/go/internal/trackerindex/index.go:3160-3179, z-nile/go/internal/trackerindex/optional_locks_test.go:10-103 |
| d0881:AC2: `zn worktree` passes `--no-optional-locks` before `status`, never refreshes the linked worktree index on dirty check, and preserves clean-switch and dirty-refuse behavior. | .trackers/z-nile/issues/active/d0881/d0881.md:84 | .trackers/z-nile/issues/active/d0881/check.sh:51 | z-nile/go/internal/cmd/worktree/worktree.go:136, z-nile/go/internal/cmd/worktree/optional_locks_test.go:18-102 |
| d0881:AC3: Go hygiene passes (`gofmt`, `go vet`, `sigguard`, and `./internal/trackerindex`, `./internal/cmd/worktree`, `./internal/modtest` tests). | .trackers/z-nile/issues/active/d0881/d0881.md:137 | .trackers/z-nile/issues/active/d0881/check.sh:53 | z-nile/go/internal/trackerindex/index.go:338-386, z-nile/go/internal/trackerindex/optional_locks_test.go:10-103, z-nile/go/internal/cmd/worktree/worktree.go:136, z-nile/go/internal/cmd/worktree/optional_locks_test.go:18-102 |
| d0881:AC4: none | .trackers/z-nile/issues/active/d0881/d0881.md:139-140 (not a criterion; placeholder `none` under Judged) | .trackers/z-nile/issues/active/d0881/check.sh:53 (no Judged criteria) | z-nile/go/internal/trackerindex/index.go:338 (no Judged criteria) |
| d0881:AC5: none | .trackers/z-nile/issues/active/d0881/d0881.md:142-143 (not a criterion; placeholder `none` under Observed) | .trackers/z-nile/issues/active/d0881/check.sh:53 (no Observed criteria) | z-nile/go/internal/trackerindex/index.go:338 (no Observed criteria) |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/worktree/optional_locks_test.go | d0881:AC2, d0881:AC3 |
| z-nile/go/internal/cmd/worktree/worktree.go | d0881:P1, d0881:AC2, d0881:AC3 |
| z-nile/go/internal/trackerindex/index.go | d0881:P1, d0881:AC1, d0881:AC3 |
| z-nile/go/internal/trackerindex/optional_locks_test.go | d0881:AC1, d0881:AC3 |
