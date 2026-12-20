# Trace: R0364

Commit: f1522b7599e177788559e53b6d6eeada95c98740

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0709:P1: zn approve accepts multiple issue IDs in one invocation, validates them in parallel, and publishes one atomic commit per destination (origin/main, layer branch, or worktree) | .trackers/z-nile/issues/active/f0709/f0709.md:31 | .trackers/z-nile/issues/active/f0709/check.sh:37 | z-nile/go/internal/cmd/approve/batch.go:198 |
| f0709:AC1: multi-ID guards run once, non-issue IDs fail fast, IDs dedupe in order, and origin fetches run once | .trackers/z-nile/issues/active/f0709/f0709.md:37 | .trackers/z-nile/issues/active/f0709/check.sh:37 | z-nile/go/internal/cmd/approve/approve.go:105 |
| f0709:AC2: origin/main batch validates in parallel, commits atomically with 9+ ID body format, and fast-forwards once | .trackers/z-nile/issues/active/f0709/f0709.md:52 | .trackers/z-nile/issues/active/f0709/check.sh:38 | z-nile/go/internal/cmd/approve/batch.go:1052 |
| f0709:AC3: partial failures approve valid tickets with exit 1, and failed/offline publish writes per-ticket pending refs for batched --publish | .trackers/z-nile/issues/active/f0709/f0709.md:52 | .trackers/z-nile/issues/active/f0709/check.sh:39 | z-nile/go/internal/cmd/approve/batch.go:1077 |
| f0709:AC4: origin/<layer> and local worktree destinations each batch into one commit and one push, with no pending-approve fallback on origin/<layer> | .trackers/z-nile/issues/active/f0709/f0709.md:53 | .trackers/z-nile/issues/active/f0709/check.sh:40 | z-nile/go/internal/cmd/approve/batch.go:1173 |
| f0709:AC5: parallel --check prints results in deterministic input order and --check/--publish work in any flag position | .trackers/z-nile/issues/active/f0709/f0709.md:55 | .trackers/z-nile/issues/active/f0709/check.sh:41 | z-nile/go/internal/cmd/approve/batch.go:114 |
| f0709:AC6: single-ID behavior unchanged, race-free approve tests, c0594 goldens, c0283 publish pin, gofmt, go vet, sigguard, and modtest pass | .trackers/z-nile/issues/active/f0709/f0709.md:39 | .trackers/z-nile/issues/active/f0709/check.sh:42 | z-nile/go/internal/cmd/approve/place.go:243 |
| f0709:AC7: none | .trackers/z-nile/issues/active/f0709/f0709.md:148 | .trackers/z-nile/issues/active/f0709/check.sh:42 | z-nile/go/internal/cmd/approve/batch.go:198 |
| f0709:AC8: none | .trackers/z-nile/issues/active/f0709/f0709.md:151 | .trackers/z-nile/issues/active/f0709/check.sh:42 | z-nile/go/internal/cmd/approve/batch.go:198 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/approve/approve.go | f0709:P1, f0709:AC1, f0709:AC5, f0709:AC6 |
| z-nile/go/internal/cmd/approve/batch.go | f0709:P1, f0709:AC1, f0709:AC2, f0709:AC3, f0709:AC4, f0709:AC5 |
| z-nile/go/internal/cmd/approve/batch_test.go | f0709:AC1, f0709:AC2, f0709:AC3, f0709:AC6 |
| z-nile/go/internal/cmd/approve/place.go | f0709:P1, f0709:AC1, f0709:AC2, f0709:AC6 |
| z-nile/go/internal/cmd/approve/plumbing.go | f0709:AC2, f0709:AC4, f0709:AC6 |
| z-nile/go/internal/cmd/approve/walk.go | f0709:AC5, f0709:AC6 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__walk.txt | f0709:AC6 |
