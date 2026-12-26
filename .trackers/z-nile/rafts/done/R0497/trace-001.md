# Trace: R0497

Commit: e3db5f75cfac4a9b92944c6d678483a3120573e5

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0781:P1: Make c0570, d0768, and c0766 read contractHeads dynamically instead of hardcoding 5 sections so f0704 can land | .trackers/z-nile/issues/active/c0781/c0781.md:33 | .trackers/z-nile/issues/active/c0781/check.sh:12 | z-nile/tests/acceptance/c0570/fixture_test.go:211; z-nile/tests/acceptance/d0768/d0768_test.go:199; z-nile/tests/acceptance/c0766/narrow_contract_test.go:227 |
| c0781:AC1: `tests/acceptance/c0766/narrow_contract_test.go` (plus `c0570` and `d0768` Go acceptance tests) pass against both 5-section and narrowed `contractHeads` declarations. | .trackers/z-nile/issues/active/c0781/c0781.md:35 | .trackers/z-nile/issues/active/c0781/check.sh:12 | z-nile/tests/acceptance/c0570/fixture_test.go:285; z-nile/tests/acceptance/d0768/d0768_test.go:244; z-nile/tests/acceptance/c0766/narrow_contract_test.go:248 |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/c0570/fixture_test.go | c0781:P1, c0781:AC1 |
| z-nile/tests/acceptance/c0766/narrow_contract_test.go | c0781:P1, c0781:AC1 |
| z-nile/tests/acceptance/d0768/d0768_test.go | c0781:P1, c0781:AC1 |
