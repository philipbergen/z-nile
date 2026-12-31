# Harvest: R0605

## final-review-001
- F1 (erred zz-execute): one-off: build guess G1 updated `guesses.md` and `Overrides:` without regenerating `explainer.html` before launching final review 001.
- F2 (erred zz-test, upstream z-design): zz-test/kill-mutants-where-the-value-is-built
- F3 (erred zz-execute): one-off: dropped `full.rng == empty.rng` state check while migrating `f0100/blaster.spec.luau` to injected draws instead of keeping direct generator-state equality.
- F4 (erred zz-execute, upstream z-design): one-off: omitted `finite(quarters)` guard in `View.aim` when splitting `View.pointQuarters` out of `View.arrowQuarters`.
