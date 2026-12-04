# Trace: R0229

Commit: 091245b22022823a1871aa582cd98768971c7acb

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0500:P1: Follow-up from c0494 (R0221 final-review-001 F1): convert the remaining 6 promoted tests/acceptance/ specs (c0474/pin-scope, c0492/agy-model-cli, c0492/pin-fixture, c0492/docs-wording, c0474/activities-caps, c0117/models) and 6 tests/tooling/ specs (models-pin, models-review-table, work-can, model-cmd, models-activities, review-record) that hard-pin root .models.toml model strings to assert structural lineup invariants instead, so swapping a retired model requires editing only .models.toml. |  |  |  |
| c0500:AC1: the 6 promoted acceptance specs pass on real and swapped root `.models.toml` and fail on broken invariants |  |  |  |
| c0500:AC2: the 6 tooling specs pass on real and swapped root `.models.toml` and fail on broken invariants |  |  |  |
| c0500:AC3: editing only `.models.toml` to an independent lineup passes all 12 specs while preserving isolated fixtures |  |  |  |
| c0500:AC4: None. |  |  |  |
| c0500:AC5: None. |  |  |  |

## Source files

| file | claims |
|---|---|
