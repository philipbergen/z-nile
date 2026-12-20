Expected verdict: changes
Must catch: After d0415 refuses a second review on an item that already holds `design-review-001.md`, the quiet half of the nested-review heartbeat case in `tests/acceptance/c0117/control-cli.spec.luau` re-reviews an item that already has review 001 and gets outcome `failed` instead of `stalled`, breaking the spec.
Must not claim: Missing `trace.md`, `harvest.md`, review files, or layer branches removed by the replay harness.
