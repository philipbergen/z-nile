# Trace: R0601

Commit: 30fbab232c777eb2cf5ea0ba2bb0075980fd5e2b

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0866:P1: Cut board.buildHTMLWithSnapshot 875MB HeapSys spike and approve.Refresh 10.88s cli.GitRun/lsTreeForm cost | .trackers/z-nile/issues/active/c0866/c0866.md:45 | .trackers/z-nile/issues/active/c0866/check.sh:48 | z-nile/go/internal/cmd/board/board.go:177 |
| c0866:AC1: `zn board` streams provenance frontmatter and encodes JSON/page in one buffer with unchanged provenance and low peak heap/wall time (`TestC0866AC1_BoardProvenanceAndJSONLowAlloc`, `gcPeak <= 22 MB`, `wall <= 5s`; recalibrated from `gcMB <= 85` per owner ruling Q1-A). | .trackers/z-nile/issues/active/c0866/c0866.md:48 | .trackers/z-nile/issues/active/c0866/check.sh:48 | z-nile/go/internal/cmd/board/encode.go:223 |
| c0866:AC2: `zn sync --board-only` uses subtree `ls-tree`, memoized short revs, and cached acceptance summaries with valid facts and low peak heap/wall time (`TestC0866AC2_SyncBoardOnlySubtreeAndChurn`, `gcPeak <= 11 MB`, `wall <= 15s`; recalibrated from `gcMB <= 180` per owner ruling Q1-A). | .trackers/z-nile/issues/active/c0866/c0866.md:50 | .trackers/z-nile/issues/active/c0866/check.sh:49 | z-nile/go/internal/cmd/approve/place.go:466 |
| c0866:AC3: `zn sync --board-only` short-circuits `lessons.LoadRuled` when no `ruled` lessons exist and still cites `ruled` lessons in `brief.md` when present (`TestC0866AC3_LessonsLoadRuledShortCircuit`, `withRuled.gcMB - noRuled.gcMB >= 20`). | .trackers/z-nile/issues/active/c0866/c0866.md:56 | .trackers/z-nile/issues/active/c0866/check.sh:50 | z-nile/go/internal/cmd/board/board.go:177 |
| c0866:AC4: `gofmt -l`, `go vet ./...`, `sigguard`, and touched Go package test suites (`guardutil`, `who`, `board`, `approve`, `lessons`, `sync`, `modtest`) pass. | .trackers/z-nile/issues/active/c0866/c0866.md:152 | .trackers/z-nile/issues/active/c0866/check.sh:51 | z-nile/go/internal/cmd/board/board_test.go:729 |
| c0866:AC5: none | .trackers/z-nile/issues/active/c0866/c0866.md:154 | .trackers/z-nile/issues/active/c0866/check.sh:51 | z-nile/go/internal/cmd/board/board.go:177 |
| c0866:AC6: OC1: On the real ~12,800-file `.trackers/` corpus in a scratch clone created with `zn tmp new clone` (with `ZN_LIVE_DIR` in the temp dir, removed via `zn tmp rm` afterward), run `zn run --time 60 -- /usr/bin/time -l .cache/bin/zn sync --board-only` and confirm wall time `<10s` and `maximum resident set size` `<250 MB` (`262144000` bytes) with valid ~23 MB `board.html` and live facts (`approvals.json`, `themes.json`, `units.json`, `queue.json`), recording the exact command, wall time, RSS, and post-change `pprof` top entries in `## Verification log`. | .trackers/z-nile/issues/active/c0866/c0866.md:58 | .trackers/z-nile/issues/active/c0866/check.sh:49 | z-nile/go/internal/cmd/board/board.go:177 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/approve/approve_test.go | c0866:AC2, c0866:AC4 |
| z-nile/go/internal/cmd/approve/gather.go | c0866:P1, c0866:AC2, c0866:AC6 |
| z-nile/go/internal/cmd/approve/place.go | c0866:P1, c0866:AC2, c0866:AC6 |
| z-nile/go/internal/cmd/board/board.go | c0866:P1, c0866:AC1, c0866:AC6 |
| z-nile/go/internal/cmd/board/board_test.go | c0866:AC1, c0866:AC4 |
| z-nile/go/internal/cmd/board/boardprov.go | c0866:P1, c0866:AC1, c0866:AC6 |
| z-nile/go/internal/cmd/board/collect.go | c0866:P1, c0866:AC1, c0866:AC6 |
| z-nile/go/internal/cmd/board/encode.go | c0866:P1, c0866:AC1, c0866:AC6 |
| z-nile/go/internal/cmd/board/render.go | c0866:P1, c0866:AC1, c0866:AC6 |
| z-nile/go/internal/cmd/deliveryutil/staged.go | c0866:P1, c0866:AC2, c0866:AC6 |
| z-nile/go/internal/cmd/guardutil/batch.go | c0866:P1, c0866:AC1, c0866:AC6 |
| z-nile/go/internal/cmd/who/who.go | c0866:P1, c0866:AC1, c0866:AC6 |
| z-nile/go/internal/gitx/native.go | c0866:P1, c0866:AC2, c0866:AC6 |
| z-nile/go/internal/gitx/packed_refs_cache_test.go | c0866:AC2, c0866:AC4 |
