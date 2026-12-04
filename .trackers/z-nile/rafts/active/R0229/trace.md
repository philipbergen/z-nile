# Trace: R0229

Commit: 091245b22022823a1871aa582cd98768971c7acb

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0500:P1: Follow-up from c0494 (R0221 final-review-001 F1): convert the remaining 6 promoted tests/acceptance/ specs (c0474/pin-scope, c0492/agy-model-cli, c0492/pin-fixture, c0492/docs-wording, c0474/activities-caps, c0117/models) and 6 tests/tooling/ specs (models-pin, models-review-table, work-can, model-cmd, models-activities, review-record) that hard-pin root .models.toml model strings to assert structural lineup invariants instead, so swapping a retired model requires editing only .models.toml. | .trackers/z-nile/issues/active/c0500/c0500.md:48-65 | .trackers/z-nile/issues/active/c0500/check.sh:10, .trackers/z-nile/issues/active/c0500/check.sh:11, .trackers/z-nile/issues/active/c0500/check.sh:12 (runs promoted-specs.spec.luau, tooling-specs.spec.luau, and isolated-pins.spec.luau; sequestered specs are absent from results.txt because the stack changed no source file) | none |
| c0500:AC1: the 6 promoted acceptance specs pass on real and swapped root `.models.toml` and fail on broken invariants | .trackers/z-nile/issues/active/c0500/c0500.md:51-57, .trackers/z-nile/issues/active/c0500/c0500.md:154 | .trackers/z-nile/issues/active/c0500/check.sh:10 (runs acceptance/promoted-specs.spec.luau positive full-swap and negative broken-invariant cases) | none |
| c0500:AC2: the 6 tooling specs pass on real and swapped root `.models.toml` and fail on broken invariants | .trackers/z-nile/issues/active/c0500/c0500.md:59-65, .trackers/z-nile/issues/active/c0500/c0500.md:155 | .trackers/z-nile/issues/active/c0500/check.sh:11, z-nile/tests/tooling/model-cmd.spec.luau:701, z-nile/tests/tooling/models-review-table.spec.luau:484, z-nile/tests/tooling/models-review-table.spec.luau:522 (check.sh runs acceptance/tooling-specs.spec.luau positive full-swap and negative broken-invariant cases across all 6 tooling specs and review-table-checks) | none |
| c0500:AC3: editing only `.models.toml` to an independent lineup passes all 12 specs while preserving isolated fixtures | .trackers/z-nile/issues/active/c0500/c0500.md:51-65, .trackers/z-nile/issues/active/c0500/c0500.md:73, .trackers/z-nile/issues/active/c0500/c0500.md:156 | .trackers/z-nile/issues/active/c0500/check.sh:12 (runs acceptance/isolated-pins.spec.luau independent single-file .models.toml swap and preserved isolated-fixture cases) | none |
| c0500:AC4: None. | .trackers/z-nile/issues/active/c0500/c0500.md:158-159 (vacuous - empty Judged list, not a criterion; the tool derives a claim from "None.") | .trackers/z-nile/issues/active/c0500/check.sh:14 (vacuous - empty Judged list, not a criterion; no test proves it) | none |
| c0500:AC5: None. | .trackers/z-nile/issues/active/c0500/c0500.md:161-162 (vacuous - empty Observed list, not a criterion; the tool derives a claim from "None.") | .trackers/z-nile/issues/active/c0500/check.sh:14 (vacuous - empty Observed list, not a criterion; no test proves it) | none |

## Source files

| file | claims |
|---|---|

## Changed spec files (outside watch.sourceOf)

- `z-nile/tests/acceptance/c0474/pin-scope.spec.luau` (`c0500:P1, c0500:AC1, c0500:AC3`)
- `z-nile/tests/acceptance/c0492/agy-model-cli.spec.luau` (`c0500:P1, c0500:AC1, c0500:AC3`)
- `z-nile/tests/acceptance/c0492/pin-fixture.spec.luau` (`c0500:P1, c0500:AC1, c0500:AC3`)
- `z-nile/tests/acceptance/c0492/docs-wording.spec.luau` (`c0500:P1, c0500:AC1, c0500:AC3`)
- `z-nile/tests/acceptance/c0474/activities-caps.spec.luau` (`c0500:P1, c0500:AC1, c0500:AC3`)
- `z-nile/tests/acceptance/c0117/models.spec.luau` (`c0500:P1, c0500:AC1, c0500:AC3`)
- `z-nile/tests/tooling/models-pin.spec.luau` (`c0500:P1, c0500:AC2, c0500:AC3`)
- `z-nile/tests/tooling/models-review-table.spec.luau` (`c0500:P1, c0500:AC2, c0500:AC3`)
- `z-nile/tests/tooling/work-can.spec.luau` (`c0500:P1, c0500:AC2, c0500:AC3`)
- `z-nile/tests/tooling/model-cmd.spec.luau` (`c0500:P1, c0500:AC2, c0500:AC3`)
- `z-nile/tests/tooling/models-activities.spec.luau` (`c0500:P1, c0500:AC2, c0500:AC3`)
- `z-nile/tests/tooling/review-record.spec.luau` (`c0500:P1, c0500:AC2, c0500:AC3`)
