# Trace: R0497

Commit: e3db5f75cfac4a9b92944c6d678483a3120573e5

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0781:P1: Make c0570, d0768, and c0766 read contractHeads dynamically instead of hardcoding 5 sections so f0704 can land |  |  |  |
| c0781:AC1: `tests/acceptance/c0766/narrow_contract_test.go` (plus `c0570` and `d0768` Go acceptance tests) pass against both 5-section and narrowed `contractHeads` declarations. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/c0570/fixture_test.go |  |
| z-nile/tests/acceptance/c0766/narrow_contract_test.go |  |
| z-nile/tests/acceptance/d0768/d0768_test.go |  |
