# Trace: R0581

Commit: 0894d9d6587bd0d7601b8376c303f29e396afe95

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0837:P1: Narrow RuntimeEdges[cmd/zn] so leaf packages stop transitively pulling internal/porttest and internal/cmd/sync | .trackers/z-nile/issues/active/c0837/c0837.md:52 | .trackers/z-nile/issues/active/c0837/check.sh:36 | z-nile/go/internal/goaffected/goaffected.go:304 |
| c0837:AC1: unexercised leaf packages imported by `cmd/zn` exclude `internal/porttest` and `internal/cmd/sync` | .trackers/z-nile/issues/active/c0837/c0837.md:62 | .trackers/z-nile/issues/active/c0837/check.sh:36 | z-nile/go/internal/goaffected/goaffected.go:388 |
| c0837:AC2: `porttest`-exercised packages not imported by `internal/cmd/sync` select `internal/porttest` without `internal/cmd/sync`, including transitive deps | .trackers/z-nile/issues/active/c0837/c0837.md:59 | .trackers/z-nile/issues/active/c0837/check.sh:37 | z-nile/go/internal/goaffected/goaffected.go:109 |
| c0837:AC3: direct `cmd/zn` changes, `WatchedScripts` rows seeding `cmd/zn`, and `internal/cmd/sync` retain their edges while `cmd/zn` tests stay local | .trackers/z-nile/issues/active/c0837/c0837.md:65 | .trackers/z-nile/issues/active/c0837/check.sh:38 | z-nile/go/internal/goaffected/goaffected.go:304 |
| c0837:AC4: `gofmt`, `go vet`, `sigguard`, `goaffected`/`modtest` suites, and `f0615` real-module edge check pass | .trackers/z-nile/issues/active/c0837/c0837.md:83 | .trackers/z-nile/issues/active/c0837/check.sh:39 | z-nile/go/internal/goaffected/goaffected_test.go:330 |
| c0837:AC5: none | .trackers/z-nile/issues/active/c0837/c0837.md:147 | .trackers/z-nile/issues/active/c0837/check.sh:39 | z-nile/go/internal/goaffected/goaffected.go:304 |
| c0837:AC6: none | .trackers/z-nile/issues/active/c0837/c0837.md:150 | .trackers/z-nile/issues/active/c0837/check.sh:39 | z-nile/go/internal/goaffected/goaffected.go:304 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/goaffected/goaffected.go | c0837:P1, c0837:AC1, c0837:AC2, c0837:AC3, c0837:AC4, c0837:AC5, c0837:AC6 |
| z-nile/go/internal/goaffected/goaffected_test.go | c0837:P1, c0837:AC1, c0837:AC2, c0837:AC3, c0837:AC4 |
