# Trace: R0594

Commit: 3a33b326df217f2bd9187eab2bb4353b56b7afe2

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0854:P1: zn questions skips deleted items, empty backlog rafts, and already-ruled Open to the human bullets |  |  |  |
| d0854:AC1: `zn questions` skips dispatch `questions.md` files for missing/deleted tracker IDs by default (incrementing `skipped stale`) and shows them with `[stale: missing]` under `--all`. |  |  |  |
| d0854:AC2: `zn questions` skips dispatch `questions.md` files for non-done, non-retired rafts with empty `issues: []` by default (incrementing `skipped stale`) and shows them with `[stale: empty-raft]` under `--all`. |  |  |  |
| d0854:AC3: `zn questions` skips `## Open to the human` bullets containing an inline `RULED YYYY-MM-DD` marker. |  |  |  |
| d0854:AC4: none |  |  |  |
| d0854:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/questions/questions.go |  |
| z-nile/go/internal/cmd/questions/questions_test.go |  |
| z-nile/go/internal/questions/map.go |  |
| z-nile/go/internal/questions/map_test.go |  |
