# Trace: R0586

Commit: 2a94db271036088dc75e3dc6ebb83aab90e8d1c8

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0845:P1: Narrow f0533 report_test.go and docs_test.go for arbitrary dream --since ranges (prerequisite for f0819) |  |  |  |
| c0845:AC1: `f0533/report_test.go::TestF0533DreamRefusesAnotherWindow` rejects malformed `--since` input `"7"` with exit `2`, stderr containing `--since`, and no report written, without rejecting `"30d"`/`"2d"` or pinning `"--since takes 1d or 7d"`. |  |  |  |
| c0845:AC2: `f0533/docs_test.go::TestF0533DocsNameDream` accepts either `` `zn dream [--since 1d\/7d] [--cli <name>]` `` or `` `zn dream [--since <N><d\/w\/m\/q\/y>] [--cli <name>]` `` in the `/ dream /` row of `z-nile/skills/zz-rules/SKILL.md` while retaining required anchors. |  |  |  |
| c0845:AC3: The edited `f0533/{report_test,docs_test}.go` files pass `gofmt -l`, compile individually with `fixture_test.go`, and pass `TestF0533DreamRefusesAnotherWindow` and `TestF0533DocsNameDream` on the current checkout. |  |  |  |
| c0845:AC4: None. |  |  |  |
| c0845:AC5: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/f0533/docs_test.go |  |
| z-nile/tests/acceptance/f0533/report_test.go |  |
