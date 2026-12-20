# Trace: R0365

Commit: 0dc8d8e20b1e938182242ab77ede8441e33c1ed5

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0705:P1: Narrow z-nile/tests/acceptance/f0630/godview.test.mjs AC5 (removing only the two assertions requiring f0020 and f0021 to share data-y and have distinct data-x; keeping active state, [data-parallel-count] >= 2, and god.run-controls/god.bundling checks) so f0703 can stack same-tributary, same-tier, same-depth nodes vertically inside fixed-width tributary columns. | .trackers/z-nile/issues/active/c0705/c0705.md:20-21, .trackers/z-nile/issues/active/c0705/c0705.md:37-46 | .trackers/z-nile/issues/active/c0705/check.sh:73, .trackers/z-nile/issues/active/c0705/check.sh:75, .trackers/z-nile/issues/active/c0705/check.sh:77 | z-nile/tests/acceptance/f0630/godview.test.mjs:450-457 |
| c0705:AC1: godview.test.mjs removes only the two AC5 data-y/data-x assertions under whole-file @tests/lib/pin checks, done/f0630/check.sh updates only G=, and no undeclared promoted spec or z-nile/app file changes | .trackers/z-nile/issues/active/c0705/c0705.md:37-54, .trackers/z-nile/issues/active/c0705/c0705.md:142 | .trackers/z-nile/issues/active/c0705/check.sh:73 (`check "AC1: ..."` runs `narrowed.spec.luau` cases `godview.test.mjs removes only the two AC5 data-y/data-x assertions while preserving all kept AC5 assertions` and `no undeclared promoted acceptance spec, done check.sh, or z-nile/app file is changed`) | z-nile/tests/acceptance/f0630/godview.test.mjs:450-457 |
| c0705:AC2: f0630/godview.test.mjs AC5 passes when f0020 and f0021 are stacked vertically (same data-x, distinct data-y) while keeping active state, [data-parallel-count] >= 2, and mock slot checks | .trackers/z-nile/issues/active/c0705/c0705.md:38-41, .trackers/z-nile/issues/active/c0705/c0705.md:143 | .trackers/z-nile/issues/active/c0705/check.sh:75 (`check "AC2: ..."` runs `run_stacked_ac5` on `f0630/godview.test.mjs` AC5 against vertically stacked `live.js`) | z-nile/tests/acceptance/f0630/godview.test.mjs:450-476 |
| c0705:AC3: done/f0630/check.sh G= digest matches the narrowed godview.test.mjs and all f0630 godview.test.mjs checks pass on z-nile/app | .trackers/z-nile/issues/active/c0705/c0705.md:42-46, .trackers/z-nile/issues/active/c0705/c0705.md:144 | .trackers/z-nile/issues/active/c0705/check.sh:77 (`check "AC3: ..."` runs `run_f0630_godview_and_digest` checking `done/f0630/check.sh` `G=` digest and all `f0630/godview.test.mjs` checks on `z-nile/app`) | z-nile/tests/acceptance/f0630/godview.test.mjs:450-476 |
| c0705:AC4: none | .trackers/z-nile/issues/active/c0705/c0705.md:147 (not a criterion; vacuous `none` under `### Judged` from which `./zn trace` derives a row) | .trackers/z-nile/issues/active/c0705/check.sh:73 (vacuous: no Judged criterion exists to test) | z-nile/tests/acceptance/f0630/godview.test.mjs:450 (vacuous: no code serves an empty Judged section) |
| c0705:AC5: none | .trackers/z-nile/issues/active/c0705/c0705.md:150 (not a criterion; vacuous `none` under `### Observed` from which `./zn trace` derives a row) | .trackers/z-nile/issues/active/c0705/check.sh:73 (vacuous: no Observed criterion exists to test) | z-nile/tests/acceptance/f0630/godview.test.mjs:450 (vacuous: no code serves an empty Observed section) |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/f0630/godview.test.mjs | c0705:P1, c0705:AC1, c0705:AC2, c0705:AC3 |

Done-issue digest update (under `.trackers/`, so outside `## Source files`):
- `.trackers/z-nile/issues/done/f0630/check.sh` (line 22, `G=` masked SHA-256 digest): `c0705:P1`, `c0705:AC1`, `c0705:AC3`
