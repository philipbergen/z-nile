# Trace: R0604

Commit: a5d8b9a54bb711bef6368ea51b1b7c2de881d8a4

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0868:P1: Stream spendutil.HistoryRead to cut cold board RSS from 900MB to ~240MB and trim warm wall under 10s | .trackers/z-nile/issues/active/c0868/c0868.md:42 (R1-R4 streaming ParseHistoryReader, streamHistory, HistoryRead/HistoryDoneDays wiring, and real-corpus budget) | .trackers/z-nile/issues/active/c0868/check.sh:48 (AC1 TestC0868AC1_ColdHistoryReadStreamingLowPeak; real-corpus cold/warm RSS and wall recorded in Verification log) | z-nile/go/internal/cmd/spendutil/history.go:196 |
| c0868:AC1: cold `HistoryRead` streams a >60 MB diff (including >70 KiB lines) with low peak heap (`gcPeak <= 35 MB`) and identical warm replay (`TestC0868AC1_ColdHistoryReadStreamingLowPeak`). | .trackers/z-nile/issues/active/c0868/c0868.md:42 (R1 ParseHistoryReader, R2 streamHistory, R3 HistoryRead) | .trackers/z-nile/issues/active/c0868/check.sh:48 (runs TestC0868AC1_ColdHistoryReadStreamingLowPeak) | z-nile/go/internal/cmd/spendutil/history.go:487 |
| c0868:AC2: `HistoryRead` and `HistoryDoneDays` preserve lifecycle timestamps, compaction-cut `FirstAt` exclusion, and >70 KiB line handling (`TestC0868AC2_HistoryAndDoneDaysParity`). | .trackers/z-nile/issues/active/c0868/c0868.md:68 (R3 HistoryRead and HistoryDoneDays wiring, R1 ParseHistoryReader) | .trackers/z-nile/issues/active/c0868/check.sh:49 (runs TestC0868AC2_HistoryAndDoneDaysParity) and z-nile/go/internal/cmd/spendutil/history_firstat_test.go:361 (TestHistoryReadAndDoneDaysStreamingCompactionMap, added for final-review-001 F1) | z-nile/go/internal/cmd/spendutil/history.go:714 |
| c0868:AC3: `gofmt -l`, `go vet ./...`, `sigguard`, and touched Go package test suites (`spendutil`, `board`, `metrics`, `stats`, `sync`, `modtest`) pass. | .trackers/z-nile/issues/active/c0868/c0868.md:151 (AC3 and Regression guard) | .trackers/z-nile/issues/active/c0868/check.sh:50 (hygiene_and_tests runs gofmt, go vet, sigguard, and the six Go suites including history_firstat_test.go) | z-nile/go/internal/cmd/spendutil/history.go:74 |
| c0868:AC4: none | .trackers/z-nile/issues/active/c0868/c0868.md:154 (not a criterion; placeholder `- none` under Judged that the tool derives a claim from) | .trackers/z-nile/issues/active/c0868/check.sh:50 (not a criterion; placeholder row derived from Judged none) | z-nile/go/internal/cmd/spendutil/history.go:196 (not a criterion; stack changed history.go) |
| c0868:AC5: OC1: On the real ~12,900-file `.trackers/` corpus in a scratch clone created with `zn tmp new clone` (with `ZN_LIVE_DIR` in the temp dir, removed via `zn tmp rm` afterward), run cold (without `.cache/tracker-history.json`) and warm `zn run --time 60 -- /usr/bin/time -l <zn> sync --board-only` and confirm cold wall `<20s` and max RSS `<=250 MiB` (`262144000` bytes), warm wall `<10s` and max RSS `<=250 MiB`, and unchanged `tracker-history.json` / valid ~23 MB `board.html` and live facts (`approvals.json`, `themes.json`, `units.json`, `queue.json`), recording the exact commands, wall times, RSS, and parity result in `## Verification log`. | .trackers/z-nile/issues/active/c0868/c0868.md:73 (R4 real-corpus cold and warm budget; Observed OC1) | .trackers/z-nile/issues/active/c0868/check.sh:48 (automated streaming proxy AC1; manual OC1 benchmark including origin/main vs R0604 cold parity SHA-256 recorded in c0868.md Verification log for final-review-001 F2) | z-nile/go/internal/cmd/spendutil/history.go:851 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/spendutil/history.go | c0868:P1, c0868:AC1, c0868:AC2, c0868:AC3, c0868:AC5 |
| z-nile/go/internal/cmd/spendutil/history_firstat_test.go | c0868:AC1, c0868:AC2, c0868:AC3 |
