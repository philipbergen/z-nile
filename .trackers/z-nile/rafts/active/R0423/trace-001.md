# Trace: R0423

Commit: 28a247c70d1ba1eb6f6c8ed7e849ad5c9de442a7

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0747:P1: In z-nile/go/internal/cmd/trace/trace.go, resolve CapturedText from the earliest commit whose ## Problem is non-empty instead of stopping at an empty tracker: new stub commit. | .trackers/z-nile/issues/active/c0747/c0747.md:34 | .trackers/z-nile/issues/active/c0747/check.sh:36 (`TestC0747AC1_EmptyStubFallsBackToEarliestNonEmptyProblem`) | z-nile/go/internal/cmd/trace/trace.go:324 |
| c0747:AC1: `zn trace` resolves `CapturedText` from the earliest commit with non-empty `## Problem` after an empty `tracker: new` stub. | .trackers/z-nile/issues/active/c0747/c0747.md:34 | .trackers/z-nile/issues/active/c0747/check.sh:36 (`TestC0747AC1_EmptyStubFallsBackToEarliestNonEmptyProblem`) | z-nile/go/internal/cmd/trace/trace.go:358 |
| c0747:AC2: `zn trace` preserves newest non-empty recapture, prefers post-stub fill over older capture, and skips empty stub variants. | .trackers/z-nile/issues/active/c0747/c0747.md:40 | .trackers/z-nile/issues/active/c0747/check.sh:37 (`TestC0747AC2_RecaptureAndEmptyStubVariants`) | z-nile/go/internal/cmd/trace/trace.go:318 |
| c0747:AC3: `zn trace` still fails closed with `missing captured ## Problem` when `origin/main` has only empty `## Problem` commits. | .trackers/z-nile/issues/active/c0747/c0747.md:45 | .trackers/z-nile/issues/active/c0747/check.sh:38 (`TestC0747AC3_NoNonEmptyProblemOnOriginMainFailsClosed`) | z-nile/go/internal/cmd/trace/trace.go:370 |
| c0747:AC4: Go formatting, vet, sigguard, `internal/modtest`, and `internal/cmd/trace` tests pass. | .trackers/z-nile/issues/active/c0747/c0747.md:88 | .trackers/z-nile/issues/active/c0747/check.sh:39 (`ac4`, running `TestResolveCapturedText`) | z-nile/go/internal/cmd/trace/trace_test.go:74 |
| c0747:AC5: none | .trackers/z-nile/issues/active/c0747/c0747.md:153 (vacuous: `### Judged` is `none`; not a criterion) | .trackers/z-nile/issues/active/c0747/check.sh:41 (vacuous: `### Judged` is `none`, no criterion to test; cites `finish` only to satisfy `trace --check`) | z-nile/go/internal/cmd/trace/trace.go:1 (vacuous: `### Judged` is `none`, no code implements it; cites package header only to satisfy `trace --check`) |
| c0747:AC6: none | .trackers/z-nile/issues/active/c0747/c0747.md:156 (vacuous: `### Observed` is `none`; not a criterion) | .trackers/z-nile/issues/active/c0747/check.sh:41 (vacuous: `### Observed` is `none`, no criterion to test; cites `finish` only to satisfy `trace --check`) | z-nile/go/internal/cmd/trace/trace.go:1 (vacuous: `### Observed` is `none`, no code implements it; cites package header only to satisfy `trace --check`) |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/trace/trace.go | c0747:P1, c0747:AC1, c0747:AC2, c0747:AC3, c0747:AC4 |
| z-nile/go/internal/cmd/trace/trace_test.go | c0747:AC4 |
