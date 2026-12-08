# Harvest: R0248

- final-review-001 F1 (erred zz-test, upstream z-design): zz-test/source-text-pins-read-the-code
- final-review-001 F2 (erred z-design, upstream zz-review): one-off: c0441's multi-command watch filter (its design review F2 answer) was sized for the split layer alone and set no bound, so an ordinary two-command layer lost the Capture union
- final-review-001 F3 (erred zz-execute): one-off: the three waived watch files were left on `main.luau` after the split changed what `main.luau` holds
- final-review-001 F4 (erred z-design): one-off: zz-test's "only writer" line and six engine comments still described the pre-split `main.luau`
- final-review-002 F1 (erred zz-execute): one-off: the F4 answer reworded who writes watch files and said upkeep only renames or adds, while it also removes
