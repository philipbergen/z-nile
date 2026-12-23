# Trace: R0412

Commit: eb6b39fbcf8171b852482e2576c5e7d66596678c

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0538:P1: withPromotedCopies leaves promoted acceptance copies in the worktree when interrupted before cleanup, causing ./zn commit to stage them early |  |  |  |
| d0538:AC1: promote-check cleans up created promoted copies on SIGTERM and exits 143 so the next run copies again |  |  |  |
| d0538:AC2: commit rejects untracked or staged promoted copies for unfinished issues while allowing done, wrong-home, and deletions |  |  |  |
| d0538:AC3: uninterrupted promote-check copies specs, cleans up its own dirs, and leaves pre-existing tracked dirs intact |  |  |  |
| d0538:AC4: Go hygiene, sigguard, and check/commit/modtest tests pass |  |  |  |
| d0538:AC5: none |  |  |  |
| d0538:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/check/promotecheck.go |  |
| z-nile/go/internal/cmd/check/promotecheck_test.go |  |
| z-nile/go/internal/cmd/commit/commit.go |  |
| z-nile/go/internal/cmd/commit/commit_test.go |  |
