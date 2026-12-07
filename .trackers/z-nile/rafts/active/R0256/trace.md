# Trace: R0256

Commit: eedb981b825245dda63d3067989182e5877cdc51

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0540:P1: In a clean-clone full gate without `origin/main`, `z-nile/tests/tooling/work-can.spec.luau` fails `'review-006 F3: with a real daemon, a session registered on one model that asks with another is handed nothing'` and `'workerlive reads the models file from origin/main'` because both call `workerlive.layersAtMain()` on the real checkout and `workerlive.decide` does not forward `layersOf` through `workerlive.join` and `workerlive.register` into `workerlive.canFor`. | .trackers/z-nile/issues/active/c0540/c0540.md:30 | z-nile/tests/tooling/work-can.spec.luau:957 | z-nile/engine/workerlive.luau:212, z-nile/engine/workerlive.luau:523 |
| c0540:S1: Forward optional `layersOf` through `workerlive.decide`, `workerlive.join`, `workerlive.register`, and `workerlive.canFor`, add an optional `repoDir` parameter to `workerlive.layersAtMain(repoDir)` so `'workerlive reads the models file from origin/main'` tests against a throwaway `.cache/` git fixture with and without `refs/remotes/origin/main`, and update `'review-006 F3...'` in `z-nile/tests/tooling/work-can.spec.luau` to read `agy` models from its parsed `root` layers instead of `workerlive.layersAtMain()`. | .trackers/z-nile/issues/active/c0540/c0540.md:31 | z-nile/tests/tooling/work-can.spec.luau:957 | z-nile/engine/workerlive.luau:378, z-nile/engine/workerlive.luau:391, z-nile/engine/workerlive.luau:443, z-nile/engine/workerlive.luau:449, z-nile/engine/workerlive.luau:523 |
| c0540:AC1: `tests/tooling/work-can.spec.luau` | .trackers/z-nile/issues/active/c0540/c0540.md:42 | z-nile/tests/tooling/work-can.spec.luau:957 | z-nile/engine/workerlive.luau:212 |

## Source files

| file | claims |
|---|---|
| z-nile/engine/workerlive.luau | c0540:P1, c0540:S1, c0540:AC1 |
