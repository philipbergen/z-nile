# Trace: R0365

Commit: 0dc8d8e20b1e938182242ab77ede8441e33c1ed5

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0705:P1: Narrow z-nile/tests/acceptance/f0630/godview.test.mjs AC5 (removing only the two assertions requiring f0020 and f0021 to share data-y and have distinct data-x; keeping active state, [data-parallel-count] >= 2, and god.run-controls/god.bundling checks) so f0703 can stack same-tributary, same-tier, same-depth nodes vertically inside fixed-width tributary columns. |  |  |  |
| c0705:AC1: godview.test.mjs removes only the two AC5 data-y/data-x assertions under whole-file @tests/lib/pin checks, done/f0630/check.sh updates only G=, and no undeclared promoted spec or z-nile/app file changes |  |  |  |
| c0705:AC2: f0630/godview.test.mjs AC5 passes when f0020 and f0021 are stacked vertically (same data-x, distinct data-y) while keeping active state, [data-parallel-count] >= 2, and mock slot checks |  |  |  |
| c0705:AC3: done/f0630/check.sh G= digest matches the narrowed godview.test.mjs and all f0630 godview.test.mjs checks pass on z-nile/app |  |  |  |
| c0705:AC4: none |  |  |  |
| c0705:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/f0630/godview.test.mjs |  |
