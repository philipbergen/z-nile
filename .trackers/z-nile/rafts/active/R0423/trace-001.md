# Trace: R0423

Commit: 28a247c70d1ba1eb6f6c8ed7e849ad5c9de442a7

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0747:P1: In z-nile/go/internal/cmd/trace/trace.go, resolve CapturedText from the earliest commit whose ## Problem is non-empty instead of stopping at an empty tracker: new stub commit. |  |  |  |
| c0747:AC1: `zn trace` resolves `CapturedText` from the earliest commit with non-empty `## Problem` after an empty `tracker: new` stub. |  |  |  |
| c0747:AC2: `zn trace` preserves newest non-empty recapture, prefers post-stub fill over older capture, and skips empty stub variants. |  |  |  |
| c0747:AC3: `zn trace` still fails closed with `missing captured ## Problem` when `origin/main` has only empty `## Problem` commits. |  |  |  |
| c0747:AC4: Go formatting, vet, sigguard, `internal/modtest`, and `internal/cmd/trace` tests pass. |  |  |  |
| c0747:AC5: none |  |  |  |
| c0747:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/trace/trace.go |  |
| z-nile/go/internal/cmd/trace/trace_test.go |  |
