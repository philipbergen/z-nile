# Trace: R0614

Commit: 83aca22cd2c2c442db985fb9355ce9f0d1797f37

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0881:P1: Prevent znlive trackerindex and read-only git status callers from acquiring worktree index.lock |  |  |  |
| d0881:AC1: `trackerindex` `evalWorktreeStaged` passes `--no-optional-locks` before `status`, defaults `GIT_OPTIONAL_LOCKS=0` for read-only git calls without overriding explicit values, and never refreshes the linked worktree index. |  |  |  |
| d0881:AC2: `zn worktree` passes `--no-optional-locks` before `status`, never refreshes the linked worktree index on dirty check, and preserves clean-switch and dirty-refuse behavior. |  |  |  |
| d0881:AC3: Go hygiene passes (`gofmt`, `go vet`, `sigguard`, and `./internal/trackerindex`, `./internal/cmd/worktree`, `./internal/modtest` tests). |  |  |  |
| d0881:AC4: none |  |  |  |
| d0881:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/worktree/optional_locks_test.go |  |
| z-nile/go/internal/cmd/worktree/worktree.go |  |
| z-nile/go/internal/trackerindex/index.go |  |
| z-nile/go/internal/trackerindex/optional_locks_test.go |  |
