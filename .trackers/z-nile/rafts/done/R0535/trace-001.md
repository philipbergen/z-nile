# Trace: R0535

Commit: 31fd49d1923151a0c41e22df23c7354a732e3a87

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0799:P1: Consolidate duplicated spend writer readers into spendutil.SpendWriters and read raft prep rows from members | .trackers/z-nile/issues/active/d0799/d0799.md:57 | .trackers/z-nile/issues/active/d0799/check.sh:64 | z-nile/go/internal/cmd/spendutil/reviewrec.go:24 |
| d0799:AC1: `zn model raft-review` finds member `prep` spend rows and reports `same-model` | .trackers/z-nile/issues/active/d0799/d0799.md:58 | .trackers/z-nile/issues/active/d0799/check.sh:64 | z-nile/go/internal/cmd/spendutil/reviewrec.go:24 |
| d0799:AC2: `zn spend design-review` on a raft finds member `prep` spend rows and records the `(same-model: ...)` note | .trackers/z-nile/issues/active/d0799/d0799.md:58 | .trackers/z-nile/issues/active/d0799/check.sh:65 | z-nile/go/internal/cmd/spendutil/reviewrec.go:24 |
| d0799:AC3: `deliveryutil.ReviewNoteFor` and `model.authorsOf` delegate to `spendutil.SpendWriters` with no duplicated loop or `writerPhase` | .trackers/z-nile/issues/active/d0799/d0799.md:63 | .trackers/z-nile/issues/active/d0799/check.sh:66 | z-nile/go/internal/cmd/deliveryutil/recording.go:1166 |
| d0799:AC4: touched Go packages pass `gofmt`, `go vet`, `cmd/sigguard`, and `go test -count=1` including `internal/modtest` | .trackers/z-nile/issues/active/d0799/d0799.md:122 | .trackers/z-nile/issues/active/d0799/check.sh:67 | z-nile/go/internal/cmd/model/model.go:202 |
| d0799:AC5: none | .trackers/z-nile/issues/active/d0799/d0799.md:136 | .trackers/z-nile/issues/active/d0799/check.sh:67 | z-nile/go/internal/cmd/spendutil/reviewrec.go:24 |
| d0799:AC6: none | .trackers/z-nile/issues/active/d0799/d0799.md:139 | .trackers/z-nile/issues/active/d0799/check.sh:67 | z-nile/go/internal/cmd/spendutil/reviewrec.go:24 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go | d0799:AC3, d0799:AC4 |
| z-nile/go/internal/cmd/deliveryutil/recording.go | d0799:P1, d0799:AC3, d0799:AC4 |
| z-nile/go/internal/cmd/model/model.go | d0799:P1, d0799:AC1, d0799:AC3, d0799:AC4 |
| z-nile/go/internal/cmd/model/model_test.go | d0799:AC1, d0799:AC3, d0799:AC4 |
| z-nile/go/internal/cmd/spendutil/reviewrec.go | d0799:P1, d0799:AC1, d0799:AC2, d0799:AC4 |
| z-nile/go/internal/cmd/spendutil/spendutil_test.go | d0799:AC1, d0799:AC2, d0799:AC4 |
