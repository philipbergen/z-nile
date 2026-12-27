# Trace: R0535

Commit: 31fd49d1923151a0c41e22df23c7354a732e3a87

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0799:P1: Consolidate duplicated spend writer readers into spendutil.SpendWriters and read raft prep rows from members |  |  |  |
| d0799:AC1: `zn model raft-review` finds member `prep` spend rows and reports `same-model` |  |  |  |
| d0799:AC2: `zn spend design-review` on a raft finds member `prep` spend rows and records the `(same-model: ...)` note |  |  |  |
| d0799:AC3: `deliveryutil.ReviewNoteFor` and `model.authorsOf` delegate to `spendutil.SpendWriters` with no duplicated loop or `writerPhase` |  |  |  |
| d0799:AC4: touched Go packages pass `gofmt`, `go vet`, `cmd/sigguard`, and `go test -count=1` including `internal/modtest` |  |  |  |
| d0799:AC5: none |  |  |  |
| d0799:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/recording.go |  |
| z-nile/go/internal/cmd/model/model.go |  |
| z-nile/go/internal/cmd/model/model_test.go |  |
| z-nile/go/internal/cmd/spendutil/reviewrec.go |  |
| z-nile/go/internal/cmd/spendutil/spendutil_test.go |  |
