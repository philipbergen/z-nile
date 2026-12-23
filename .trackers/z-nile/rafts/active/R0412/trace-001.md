# Trace: R0412

Commit: eb6b39fbcf8171b852482e2576c5e7d66596678c

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0538:P1: withPromotedCopies leaves promoted acceptance copies in the worktree when interrupted before cleanup, causing ./zn commit to stage them early | .trackers/z-nile/issues/active/d0538/d0538.md:55 | .trackers/z-nile/issues/active/d0538/check.sh:36, .trackers/z-nile/issues/active/d0538/check.sh:37 | z-nile/go/internal/cmd/check/promotecheck.go:189, z-nile/go/internal/cmd/commit/commit.go:120 |
| d0538:AC1: promote-check cleans up created promoted copies on SIGTERM and exits 143 so the next run copies again | .trackers/z-nile/issues/active/d0538/d0538.md:57 | .trackers/z-nile/issues/active/d0538/check.sh:36 | z-nile/go/internal/cmd/check/promotecheck.go:196 |
| d0538:AC2: commit rejects untracked or staged promoted copies for unfinished issues while allowing done, wrong-home, and deletions | .trackers/z-nile/issues/active/d0538/d0538.md:86 | .trackers/z-nile/issues/active/d0538/check.sh:37 | z-nile/go/internal/cmd/commit/commit.go:169 |
| d0538:AC3: uninterrupted promote-check copies specs, cleans up its own dirs, and leaves pre-existing tracked dirs intact | .trackers/z-nile/issues/active/d0538/d0538.md:77 | .trackers/z-nile/issues/active/d0538/check.sh:38 | z-nile/go/internal/cmd/check/promotecheck.go:225 |
| d0538:AC4: Go hygiene, sigguard, and check/commit/modtest tests pass | .trackers/z-nile/issues/active/d0538/d0538.md:174 | .trackers/z-nile/issues/active/d0538/check.sh:39 | z-nile/go/internal/cmd/check/promotecheck_test.go:80, z-nile/go/internal/cmd/commit/commit_test.go:130 |
| d0538:AC5: none | .trackers/z-nile/issues/active/d0538/d0538.md:190 | .trackers/z-nile/issues/active/d0538/check.sh:41 | z-nile/go/internal/cmd/check/promotecheck.go:189 |
| d0538:AC6: none | .trackers/z-nile/issues/active/d0538/d0538.md:193 | .trackers/z-nile/issues/active/d0538/check.sh:41 | z-nile/go/internal/cmd/commit/commit.go:169 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/check/promotecheck.go | d0538:P1, d0538:AC1, d0538:AC3 |
| z-nile/go/internal/cmd/check/promotecheck_test.go | d0538:AC1, d0538:AC3, d0538:AC4 |
| z-nile/go/internal/cmd/commit/commit.go | d0538:P1, d0538:AC2 |
| z-nile/go/internal/cmd/commit/commit_test.go | d0538:AC2, d0538:AC4 |
