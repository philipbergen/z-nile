# Trace: R0475

Commit: f41a19fdbd3975054a44addf5206e7ce9c808d57

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0735:P1: Narrow f0533/report_test.go, evalcases_test.go, and docs_test.go to allow refs/heads/dream-log and updated zz-rules/SKILL.md wording for f0725 | .trackers/z-nile/issues/active/c0735/c0735.md:35 | .trackers/z-nile/issues/active/c0735/check.sh:35 | z-nile/tests/acceptance/f0533/report_test.go:13 |
| c0735:AC1: `f0533/report_test.go::TestF0533DreamWritesOnlyTheDatedReport` passes when `./zn dream` creates and pushes `refs/heads/dream-log` and still fails if another ref, `HEAD`, the index, or a file outside `.cache` changes | .trackers/z-nile/issues/active/c0735/c0735.md:36 | .trackers/z-nile/issues/active/c0735/check.sh:35 | z-nile/tests/acceptance/f0533/report_test.go:13 |
| c0735:AC2: `f0533/evalcases_test.go::TestF0533EvalCaseHeadFromTheRound` passes when `./zn dream` creates and pushes `refs/heads/dream-log` and still fails if any other ref (such as `refs/z-nile/evals/*`) is written | .trackers/z-nile/issues/active/c0735/c0735.md:43 | .trackers/z-nile/issues/active/c0735/check.sh:37 | z-nile/tests/acceptance/f0533/evalcases_test.go:283 |
| c0735:AC3: `f0533/docs_test.go::TestF0533DocsNameDream` accepts both the current `zz-rules/SKILL.md` text and `f0725`'s updated `refs/heads/dream-log` / `(f0533, f0725)` text while still failing when required anchors are removed | .trackers/z-nile/issues/active/c0735/c0735.md:48 | .trackers/z-nile/issues/active/c0735/check.sh:39 | z-nile/tests/acceptance/f0533/docs_test.go:19 |
| c0735:AC4: The edited `f0533/{report_test,evalcases_test,docs_test}.go` files pass `gofmt -l`, compile individually with `fixture_test.go`, and pass `TestF0533DreamWritesOnlyTheDatedReport`, `TestF0533EvalCaseHeadFromTheRound`, and `TestF0533DocsNameDream` on the current checkout | .trackers/z-nile/issues/active/c0735/c0735.md:35 | .trackers/z-nile/issues/active/c0735/check.sh:41 | z-nile/tests/acceptance/f0533/report_test.go:12 |
| c0735:AC5: none | .trackers/z-nile/issues/active/c0735/c0735.md:125 | .trackers/z-nile/issues/active/c0735/check.sh:41 | z-nile/tests/acceptance/f0533/report_test.go:12 |
| c0735:AC6: none | .trackers/z-nile/issues/active/c0735/c0735.md:128 | .trackers/z-nile/issues/active/c0735/check.sh:41 | z-nile/tests/acceptance/f0533/report_test.go:12 |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/f0533/docs_test.go | c0735:P1, c0735:AC3, c0735:AC4 |
| z-nile/tests/acceptance/f0533/evalcases_test.go | c0735:P1, c0735:AC2, c0735:AC4 |
| z-nile/tests/acceptance/f0533/report_test.go | c0735:P1, c0735:AC1, c0735:AC4 |
