# Trace: R0594

Commit: 3a33b326df217f2bd9187eab2bb4353b56b7afe2

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0854:P1: zn questions skips deleted items, empty backlog rafts, and already-ruled Open to the human bullets | .trackers/z-nile/issues/active/d0854/d0854.md:43 | .trackers/z-nile/issues/active/d0854/check.sh:29 (TestD0854AC1_SkipsMissingDispatchItems; TestD0854AC2_SkipsEmptyBacklogRafts; TestD0854AC3_SkipsInlineRuledOpenHumanBullets) | z-nile/go/internal/cmd/questions/questions.go:181,258; z-nile/go/internal/questions/map.go:95 |
| d0854:AC1: `zn questions` skips dispatch `questions.md` files for missing/deleted tracker IDs by default (incrementing `skipped stale`) and shows them with `[stale: missing]` under `--all`. | .trackers/z-nile/issues/active/d0854/d0854.md:43 | .trackers/z-nile/issues/active/d0854/check.sh:29 (TestD0854AC1_SkipsMissingDispatchItems) | z-nile/go/internal/cmd/questions/questions.go:258 |
| d0854:AC2: `zn questions` skips dispatch `questions.md` files for non-done, non-retired rafts with empty `issues: []` by default (incrementing `skipped stale`) and shows them with `[stale: empty-raft]` under `--all`. | .trackers/z-nile/issues/active/d0854/d0854.md:49 | .trackers/z-nile/issues/active/d0854/check.sh:30 (TestD0854AC2_SkipsEmptyBacklogRafts) | z-nile/go/internal/cmd/questions/questions.go:181 |
| d0854:AC3: `zn questions` skips `## Open to the human` bullets containing an inline `RULED YYYY-MM-DD` marker. | .trackers/z-nile/issues/active/d0854/d0854.md:53 | .trackers/z-nile/issues/active/d0854/check.sh:31 (TestD0854AC3_SkipsInlineRuledOpenHumanBullets) | z-nile/go/internal/questions/map.go:95 |
| d0854:AC4: none | .trackers/z-nile/issues/active/d0854/d0854.md:111 (vacuous: empty Judged section; not a criterion) | .trackers/z-nile/issues/active/d0854/check.sh:33 (vacuous: empty Judged section; no judged criterion exists) | z-nile/go/internal/cmd/questions/questions.go:1 (vacuous: empty Judged section; no code required) |
| d0854:AC5: none | .trackers/z-nile/issues/active/d0854/d0854.md:114 (vacuous: empty Observed section; not a criterion) | .trackers/z-nile/issues/active/d0854/check.sh:33 (vacuous: empty Observed section; no observed criterion exists) | z-nile/go/internal/cmd/questions/questions.go:1 (vacuous: empty Observed section; no code required) |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/questions/questions.go | d0854:P1, d0854:AC1, d0854:AC2 |
| z-nile/go/internal/cmd/questions/questions_test.go | d0854:P1, d0854:AC1, d0854:AC2 |
| z-nile/go/internal/questions/map.go | d0854:P1, d0854:AC3 |
| z-nile/go/internal/questions/map_test.go | d0854:P1, d0854:AC3 |
