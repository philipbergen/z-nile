# Trace: R0598

Commit: 21b4cb3f67358c3cde68e8f8fd91bb625f31b26a

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0858:P1: Eliminate syscall storm and 880MB spike in sync --board-only and approve |  |  |  |
| c0858:AC1: `zn approve --dry-run` reuses `nativeRepo` and pack/replace caches with low GC churn, zero repo mutation, and live `refs/replace` invalidation. |  |  |  |
| c0858:AC2: `zn sync --board-only` completes `board.html` and live facts (`approvals.json`, `themes.json`, `units.json`, `queue.json`) with single-pass spend/tracker reuse and low GC churn. |  |  |  |
| c0858:AC3: `zn work queue` handles overlapping and sibling-prefix `Touched modules` without the `PathOverlaps` allocation storm. |  |  |  |
| c0858:AC4: `gofmt`, `go vet`, `sigguard`, touched Go package suites, `f0643` reader/hygiene checks, and `f0836` dry-run checks pass. |  |  |  |
| c0858:AC5: none |  |  |  |
| c0858:AC6: OC1: On the real ~12,726-file `.trackers/` corpus, time `zn sync --board-only` and `zn approve --dry-run <id>` with `/usr/bin/time -l` and confirm wall time `<10s` and peak RSS `<250 MB` with unchanged output. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/approve/approve_test.go |  |
| z-nile/go/internal/cmd/approve/dryrun.go |  |
| z-nile/go/internal/cmd/approve/gather.go |  |
| z-nile/go/internal/cmd/approve/place.go |  |
| z-nile/go/internal/cmd/board/board.go |  |
| z-nile/go/internal/cmd/board/board_test.go |  |
| z-nile/go/internal/cmd/board/collect.go |  |
| z-nile/go/internal/cmd/board/read.go |  |
| z-nile/go/internal/cmd/query/workstreams.go |  |
| z-nile/go/internal/cmd/query/workstreams_test.go |  |
| z-nile/go/internal/cmd/work/workpick.go |  |
| z-nile/go/internal/cmd/work/workread.go |  |
| z-nile/go/internal/cmd/work/workwalk.go |  |
| z-nile/go/internal/gitx/native.go |  |
| z-nile/go/internal/gitx/native_test.go |  |
| z-nile/go/internal/gitx/reader.go |  |
| z-nile/go/internal/gitx/reader_test.go |  |
| z-nile/go/internal/store/tracker.go |  |
| z-nile/go/internal/store/tracker_test.go |  |
