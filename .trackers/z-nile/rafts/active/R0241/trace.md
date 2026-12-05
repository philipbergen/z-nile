# Trace: R0241

Commit: 169ee2c6f9ef3546fd90da2c21cfc91648d46abd

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0510:P1: Two exact-equality `diff --name-only` assertions in `z-nile/tests/acceptance/c0072/land.spec.luau` (lines 106-107 and 158-159) fail when `ZN_DISPATCH` is unset because `cmd.land` now also commits an auto-written `.trackers/pickman/issues/{id}/spend.d/*.tsv` file alongside `{id}.md`. |  |  |  |
| c0510:S1: Update the two assertions in `z-nile/tests/acceptance/c0072/land.spec.luau` (lines 106-107 and 158-159, declared via `Overrides: tests/acceptance/c0072/land.spec.luau`) to accept `.trackers/pickman/issues/{id}/spend.d/*.tsv` alongside `.trackers/pickman/issues/{id}/{id}.md`. |  |  |  |
| c0510:AC1: `tests/acceptance/c0072/land.spec.luau` |  |  |  |
| c0510:AC2: None. |  |  |  |
| c0510:AC3: None. |  |  |  |

## Source files

| file | claims |
|---|---|
