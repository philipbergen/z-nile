# Trace: R0577

Commit: dc4d78e5058976cdf73a8b78e6cba0ac85dafc1d

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0436:P1: One set of stage names for a ticket: idea, design, code, review, approval, landed | .trackers/z-nile/issues/active/c0436/c0436.md:56 | .trackers/z-nile/issues/active/c0436/check.sh:58 | z-nile/go/internal/dispatch/steps.go:122 |
| c0436:AC1: User-facing dispatch messages name z-idea and z-code while stored step keys z-ticket and z-run stay intact | .trackers/z-nile/issues/active/c0436/c0436.md:56 | .trackers/z-nile/issues/active/c0436/check.sh:58 | z-nile/go/internal/dispatch/steps.go:122 |
| c0436:AC2: Board renames Done group label to Landed, keeps Ready column label, and shows closed/retired items as closed outside the Kanban columns | .trackers/z-nile/issues/active/c0436/c0436.md:67 | .trackers/z-nile/issues/active/c0436/check.sh:59 | z-nile/templates/board.html:158 |
| c0436:AC3: README.html matches Q1 Option C and zz-rules states the canonical seven-stage plus closed mapping table | .trackers/z-nile/issues/active/c0436/c0436.md:91 | .trackers/z-nile/issues/active/c0436/check.sh:60 | z-nile/README.html:340 |
| c0436:AC4: Go hygiene (gofmt, go vet, and affected package tests) passes | .trackers/z-nile/issues/active/c0436/c0436.md:191 | .trackers/z-nile/issues/active/c0436/check.sh:61 | z-nile/go/internal/cmd/board/board_test.go:350 |

## Source files

| file | claims |
|---|---|
| z-nile/README.html | c0436:P1, c0436:AC3 |
| z-nile/go/internal/cmd/board/board_test.go | c0436:AC2, c0436:AC4 |
| z-nile/go/internal/cmd/board/collect.go | c0436:P1, c0436:AC2 |
| z-nile/go/internal/cmd/board/model.go | c0436:P1, c0436:AC2 |
| z-nile/go/internal/cmd/dispatch/exchange.go | c0436:P1, c0436:AC1 |
| z-nile/go/internal/cmd/dispatch/run_test.go | c0436:AC1, c0436:AC4 |
| z-nile/go/internal/cmd/dispatch/step.go | c0436:P1, c0436:AC1 |
| z-nile/go/internal/dispatch/chain.go | c0436:P1, c0436:AC1 |
| z-nile/go/internal/dispatch/steps.go | c0436:P1, c0436:AC1 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-ready.txt | c0436:AC1, c0436:AC4 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__flushes-a-run-row.txt | c0436:AC1, c0436:AC4 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__other-review-modes.txt | c0436:AC1, c0436:AC4 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__rafting-gate.txt | c0436:AC1, c0436:AC4 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__refused.txt | c0436:AC1, c0436:AC4 |
| z-nile/templates/board.html | c0436:P1, c0436:AC2 |
| z-nile/tests/acceptance/c0594/golden-dispatch__chain-ready.txt | c0436:AC1 |
| z-nile/tests/acceptance/c0594/golden-dispatch__flushes-a-run-row.txt | c0436:AC1 |
| z-nile/tests/acceptance/c0594/golden-dispatch__other-review-modes.txt | c0436:AC1 |
| z-nile/tests/acceptance/c0594/golden-dispatch__rafting-gate.txt | c0436:AC1 |
| z-nile/tests/acceptance/c0594/golden-dispatch__refused.txt | c0436:AC1 |
