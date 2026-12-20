# Trace: R0355

Commit: 7ff3b8593b40934d30c0eff61da0b60094282dad

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0705:P1: Narrow z-nile/tests/acceptance/f0630/godview.test.mjs AC5 (removing only the two assertions requiring f0020 and f0021 to share data-y and have distinct data-x; keeping active state, [data-parallel-count] >= 2, and god.run-controls/god.bundling checks) so f0703 can stack same-tributary, same-tier, same-depth nodes vertically inside fixed-width tributary columns. | .trackers/z-nile/issues/active/c0705/c0705.md:37 | .trackers/z-nile/issues/active/c0705/check.sh:53 | z-nile/tests/acceptance/f0630/godview.test.mjs:450 |
| c0705:AC1: godview.test.mjs removes only the two AC5 data-y/data-x assertions under whole-file @tests/lib/pin checks, done/f0630/check.sh updates only G=, and no undeclared promoted spec or z-nile/app file changes | .trackers/z-nile/issues/active/c0705/c0705.md:50 | .trackers/z-nile/issues/active/c0705/check.sh:53 | z-nile/tests/acceptance/f0630/godview.test.mjs:450 |
| c0705:AC2: f0630/godview.test.mjs AC5 passes when f0020 and f0021 are stacked vertically (same data-x, distinct data-y) while keeping active state, [data-parallel-count] >= 2, and mock slot checks | .trackers/z-nile/issues/active/c0705/c0705.md:51 | .trackers/z-nile/issues/active/c0705/check.sh:55 | z-nile/tests/acceptance/f0630/godview.test.mjs:450 |
| c0705:AC3: done/f0630/check.sh G= digest matches the narrowed godview.test.mjs and all f0630 godview.test.mjs checks pass on z-nile/app | .trackers/z-nile/issues/active/c0705/c0705.md:52 | .trackers/z-nile/issues/active/c0705/check.sh:57 | z-nile/tests/acceptance/f0630/godview.test.mjs:450 (plus G= digest in done/f0630/check.sh) |
| c0705:AC4: none | .trackers/z-nile/issues/active/c0705/c0705.md:142 (vacuous; empty Judged section) | .trackers/z-nile/issues/active/c0705/check.sh:53 (vacuous; empty Judged section, no Judged criterion) | z-nile/tests/acceptance/f0630/godview.test.mjs:450 (vacuous; empty Judged section, nothing implemented) |
| c0705:AC5: none | .trackers/z-nile/issues/active/c0705/c0705.md:145 (vacuous; empty Observed section) | .trackers/z-nile/issues/active/c0705/check.sh:53 (vacuous; empty Observed section, no Observed criterion) | z-nile/tests/acceptance/f0630/godview.test.mjs:450 (vacuous; empty Observed section, nothing implemented) |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/f0630/godview.test.mjs | c0705:P1, c0705:AC1, c0705:AC2, c0705:AC3 |
