# Trace: R0478

Commit: da59a229c37fb4635e512f5a97a34408beaf641f

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0769:P1: `z-nile/go/internal/porttest/port_golden_test.go` and its byte-identical promoted acceptance copy `z-nile/tests/acceptance/c0594/port_golden_test.go` capture `zn work next stream` with host `PATH` (including macOS `/usr/bin/zprint`) and compare both `stdout` and `stderr` byte-for-byte against `golden-work__nothing-ready.txt` with no `data.kalloc.1024:` line stripping. |  |  |  |
| c0769:P2: Because `d0426` emits the `data.kalloc.1024: <count> (warn <warn>, refuse <refuse>)` line on `stderr` whenever `zprint` is readable (keeping `zn work next` stdout pure, owner ruling 2026-12-24), both mirrored `port_golden_test.go` files fail on macOS when `d0426` lands unless narrowed first. |  |  |  |
| c0769:S1: Add a narrow stderr sanitizer helper (parallel to the existing `portIdeaHint` helper) to both `z-nile/go/internal/porttest/port_golden_test.go` and `z-nile/tests/acceptance/c0594/port_golden_test.go` that strips only an optional `data.kalloc.1024: ...` diagnostic line from captured `stderr` before golden comparison, keeping both files byte-identical and green both before and after `d0426` lands on macOS and Linux. |  |  |  |
| c0769:AC1: both copies of port_golden_test.go are byte-identical, define portKzoneStderr and call it after portIdeaHint before comparison, preserve c0633 and c0716 anchors, and change no unrelated file in porttest or c0594 |  |  |  |
| c0769:AC2: portKzoneStderr strips only optional well-formed data.kalloc.1024 lines in work/ stderr blocks, leaves stdout, other stderr lines, clean goldens, and non-work cases untouched, and fails closed on malformed lines |  |  |  |
| c0769:AC3: port_golden_test.go and acceptance/unit Go files are gofmt-clean with no Luau, go vet passes, and work/ goldens pass under pickman_signal_jail |  |  |  |
| c0769:AC4: none |  |  |  |
| c0769:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/porttest/kzone_stderr_test.go |  |
| z-nile/go/internal/porttest/port_golden_test.go |  |
| z-nile/tests/acceptance/c0594/port_golden_test.go |  |
