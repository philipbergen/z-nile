# Trace: R0522

Commit: 548f3e90acbb89ebc44cb2cb8c3afa6d48464c0e

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0793:P1: `portBoard(t, path, false)` in `z-nile/go/internal/porttest/port_cases_test.go:463-482` and its byte-identical promoted twin `z-nile/tests/acceptance/c0594/port_cases_test.go:463-482` strips volatile host/date keys (`asOf`, `charts`, `stats`) before comparing `board/out` byte-for-byte against `golden-board__out.txt`, but does not strip `"kzone"`, so `TestPortGolden/board/out` fails on macOS once `d0426` (`R0492`) populates `Model.Kzone` in `<script id="board-data">`. | .trackers/z-nile/issues/active/c0793/c0793.md:42 | .trackers/z-nile/issues/active/c0793/check.sh:12 | z-nile/go/internal/porttest/port_cases_test.go:481 |
| c0793:S1: Add `delete(data, "kzone")` inside the existing `if !dated` block of `portBoard` in both `z-nile/go/internal/porttest/port_cases_test.go` and `z-nile/tests/acceptance/c0594/port_cases_test.go` (keeping both files byte-identical and `dated == true` unchanged), with a unit test verifying `portBoard` strips `"kzone"` when `dated == false` and preserves it when `dated == true`. | .trackers/z-nile/issues/active/c0793/c0793.md:43 | .trackers/z-nile/issues/active/c0793/check.sh:12 | z-nile/go/internal/porttest/port_cases_test.go:481; z-nile/tests/acceptance/c0594/port_cases_test.go:481 |
| c0793:AC1: `z-nile/go/internal/porttest/port_cases_test.go` strips `"kzone"` when `dated == false`, keeps it when `dated == true`, and is byte-identical to `z-nile/tests/acceptance/c0594/port_cases_test.go`. | .trackers/z-nile/issues/active/c0793/c0793.md:43 | .trackers/z-nile/issues/active/c0793/check.sh:12 | z-nile/go/internal/porttest/port_cases_test.go:481; z-nile/tests/acceptance/c0594/port_cases_test.go:481 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/porttest/port_cases_test.go | c0793:P1, c0793:S1, c0793:AC1 |
| z-nile/tests/acceptance/c0594/port_cases_test.go | c0793:P1, c0793:S1, c0793:AC1 |
