# Trace: R0232

Commit: d87dbfba32d873c3d1610b138399943dee144351

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0503:P1: `z-nile/tests/tooling/restack-guard.spec.luau` and `z-nile/tests/tooling/restack-stray.spec.luau` fail because `checkpaths.lintItem` in `z-nile/engine/checkpaths.luau` rejects negated existence checks (`test ! -f`, `test ! -e`, `[[ ! -f`, `[[ ! -e`) as missing paths, and `z-nile/engine/checkpaths.luau` is missing from `z-nile/tests/tooling/restack-guard.watch.txt` and `z-nile/tests/tooling/restack-stray.watch.txt`. |  |  |  |
| d0503:S1: Update `z-nile/engine/checkpaths.luau` so negated existence checks (`test ! -f`, `test ! -e`, `[[ ! -f`, `[[ ! -e`) are not rejected as missing paths, and add `z-nile/engine/checkpaths.luau` to `z-nile/tests/tooling/restack-guard.watch.txt` and `z-nile/tests/tooling/restack-stray.watch.txt` so both specs pass. |  |  |  |
| d0503:AC1: `tests/tooling/checkpaths-lint.spec.luau` (with `tests/tooling/restack-guard.spec.luau` and `tests/tooling/restack-stray.spec.luau`) passes |  |  |  |
| d0503:AC2: None. |  |  |  |
| d0503:AC3: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/engine/checkpaths.luau |  |
