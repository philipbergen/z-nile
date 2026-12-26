# Trace: R0504

Commit: b043019f0521007777d515f218a5706ad5ca52ac

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0783:P1: Allow bare zn or ./zn in promoted skill-doc assertions of c0713, d0295, f0339, f0663, and f0744 so c0485 can sweep live skills | .trackers/z-nile/issues/active/c0783/c0783.md:40 | .trackers/z-nile/issues/active/c0783/check.sh:25 | z-nile/tests/acceptance/c0713/negation_test.go:198 |
| c0783:AC1: `go test ./tests/acceptance/c0713 ./tests/acceptance/d0295 ./tests/acceptance/f0339 ./tests/acceptance/f0663 ./tests/acceptance/f0744` | .trackers/z-nile/issues/active/c0783/c0783.md:69 | .trackers/z-nile/issues/active/c0783/check.sh:25 | z-nile/tests/acceptance/c0713/negation_test.go:198 |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/c0713/negation_test.go | c0783:P1, c0783:AC1 |
| z-nile/tests/acceptance/d0295/order_test.go | c0783:P1, c0783:AC1 |
| z-nile/tests/acceptance/f0339/docs_and_template_test.go | c0783:P1, c0783:AC1 |
| z-nile/tests/acceptance/f0663/finish_status_test.go | c0783:P1, c0783:AC1 |
| z-nile/tests/acceptance/f0744/decisions_test.go | c0783:P1, c0783:AC1 |
