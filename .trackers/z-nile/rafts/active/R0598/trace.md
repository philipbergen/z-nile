# Trace: R0598

Commit: 725224800bb2ef58b3313c0438d2ddc8de551fe0

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0858:P1: Eliminate syscall storm and 880MB spike in sync --board-only and approve | .trackers/z-nile/issues/active/c0858/c0858.md:37 | .trackers/z-nile/issues/active/c0858/check.sh:66 | z-nile/go/internal/gitx/reader.go:392 |
| c0858:AC1: `zn approve --dry-run` reuses `nativeRepo` and pack/replace caches with low GC churn, zero repo mutation, and live `refs/replace` invalidation. | .trackers/z-nile/issues/active/c0858/c0858.md:54 | .trackers/z-nile/issues/active/c0858/check.sh:66 | z-nile/go/internal/gitx/reader.go:392 |
| c0858:AC2: `zn sync --board-only` completes `board.html` and live facts (`approvals.json`, `themes.json`, `units.json`, `queue.json`) with single-pass spend/tracker reuse and low GC churn. | .trackers/z-nile/issues/active/c0858/c0858.md:68 | .trackers/z-nile/issues/active/c0858/check.sh:67 | z-nile/go/internal/cmd/board/board.go:163 |
| c0858:AC3: `zn work queue` handles overlapping and sibling-prefix `Touched modules` without the `PathOverlaps` allocation storm. | .trackers/z-nile/issues/active/c0858/c0858.md:89 | .trackers/z-nile/issues/active/c0858/check.sh:68 | z-nile/go/internal/cmd/query/workstreams.go:24 |
| c0858:AC4: `gofmt`, `go vet`, `sigguard`, touched Go package suites, `f0643` reader/hygiene checks, and `f0836` dry-run checks pass. | .trackers/z-nile/issues/active/c0858/c0858.md:435 | .trackers/z-nile/issues/active/c0858/check.sh:69 | z-nile/go/internal/gitx/native.go:882 |
| c0858:AC5: none | .trackers/z-nile/issues/active/c0858/c0858.md:437 | .trackers/z-nile/issues/active/c0858/check.sh:69 | z-nile/go/internal/gitx/reader.go:392 |
| c0858:AC6: OC1: On the real ~12,726-file `.trackers/` corpus, time `zn sync --board-only` and `zn approve --dry-run <id>` with `/usr/bin/time -l` and confirm wall time `<10s` and peak RSS `<250 MB` with unchanged output. | not met: "A: Accept R1–R5 + F1/F3/F4 fixes and defer OC1/F2 (the remaining board.buildHTMLWithSnapshot 1.82GB alloc / 875MB HeapSys spike and approve.Refresh 10.88s cli.GitRun + lsTreeForm loop) to follow-up chore c0866 (`exchange/004-answer.md`)." | .trackers/z-nile/issues/active/c0858/check.sh:67 | z-nile/go/internal/cmd/board/board.go:163 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/approve/approve_test.go | c0858:AC2, c0858:AC4 |
| z-nile/go/internal/cmd/approve/dryrun.go | c0858:AC1, c0858:P1 |
| z-nile/go/internal/cmd/approve/gather.go | c0858:AC2, c0858:P1 |
| z-nile/go/internal/cmd/approve/place.go | c0858:AC1, c0858:AC2, c0858:P1 |
| z-nile/go/internal/cmd/board/board.go | c0858:AC2, c0858:AC6, c0858:P1 |
| z-nile/go/internal/cmd/board/board_test.go | c0858:AC2, c0858:AC4 |
| z-nile/go/internal/cmd/board/collect.go | c0858:AC2, c0858:P1 |
| z-nile/go/internal/cmd/board/read.go | c0858:AC2, c0858:P1 |
| z-nile/go/internal/cmd/query/workstreams.go | c0858:AC3, c0858:P1 |
| z-nile/go/internal/cmd/query/workstreams_test.go | c0858:AC3, c0858:AC4 |
| z-nile/go/internal/cmd/work/workpick.go | c0858:AC2, c0858:AC3, c0858:P1 |
| z-nile/go/internal/cmd/work/workread.go | c0858:AC2, c0858:AC3, c0858:P1 |
| z-nile/go/internal/cmd/work/workwalk.go | c0858:AC2, c0858:AC3, c0858:P1 |
| z-nile/go/internal/gitx/export_test.go | c0858:AC1, c0858:AC4 |
| z-nile/go/internal/gitx/native.go | c0858:AC1, c0858:AC4, c0858:P1 |
| z-nile/go/internal/gitx/native_test.go | c0858:AC1, c0858:AC4 |
| z-nile/go/internal/gitx/nativewrite.go | c0858:AC1, c0858:AC4 |
| z-nile/go/internal/gitx/reader.go | c0858:AC1, c0858:P1 |
| z-nile/go/internal/gitx/reader_test.go | c0858:AC1, c0858:AC4 |
| z-nile/go/internal/store/tracker.go | c0858:AC2, c0858:P1 |
| z-nile/go/internal/store/tracker_test.go | c0858:AC2, c0858:AC4 |
