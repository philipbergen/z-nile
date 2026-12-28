# Trace: R0580

Commit: 469df9e1bf7db824a558189484b83ed907c3ac95

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0839:P1: Tighten coarse WatchedScripts folder prefixes in goaffected.go to exact files/subpaths each package reads | .trackers/z-nile/issues/active/c0839/c0839.md:38 | .trackers/z-nile/issues/active/c0839/check.sh:13 | z-nile/go/internal/goaffected/goaffected.go:67 |
| c0839:AC1: `go test ./internal/modtest ./internal/goaffected` | .trackers/z-nile/issues/active/c0839/c0839.md:77 | .trackers/z-nile/issues/active/c0839/check.sh:13 | z-nile/go/internal/goaffected/goaffected.go:67 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/board/board_test.go | c0839:P1, c0839:AC1 |
| z-nile/go/internal/cmd/sync/sync_test.go | c0839:P1, c0839:AC1 |
| z-nile/go/internal/goaffected/goaffected.go | c0839:P1, c0839:AC1 |
| z-nile/go/internal/goaffected/goaffected_test.go | c0839:P1, c0839:AC1 |
| z-nile/go/internal/raftcheck/raftcheck_test.go | c0839:P1, c0839:AC1 |
