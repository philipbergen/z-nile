# Trace: R0242

Commit: f24713ed172420b1250410b52076060c1ed3af8e

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0511:P1: `z-nile/engine/checkpaths.luau` treats the string operand of bash string-length tests (`test -n <str>`, `test -z <str>`, `[ -n <str> ]`, `[ -z <str> ]`, `[[ -n <str> ]]`, `[[ -z <str> ]]`) as a file-existence path reference, causing `tests/acceptance/c0067/ready.spec.luau` to fail 2 of 19 cases on `main`. | `.trackers/z-nile/issues/active/d0511/d0511.md:32` | `z-nile/tests/tooling/checkpaths-lint.spec.luau:287` (`-n and -z string-length test operands in test, [, and [[ are not treated as path literals`) | `z-nile/engine/checkpaths.luau:819-825` |
| d0511:S1: Update `z-nile/engine/checkpaths.luau` so `-n` and `-z` string-length test operands are not treated as file-existence path references, add a unit test pinning that behavior, and verify `tests/acceptance/c0067/ready.spec.luau` passes all 19 of 19 cases. | `.trackers/z-nile/issues/active/d0511/d0511.md:33` | `z-nile/tests/tooling/checkpaths-lint.spec.luau:287` (`-n and -z string-length test operands in test, [, and [[ are not treated as path literals`) | `z-nile/engine/checkpaths.luau:819-825` |
| d0511:AC1: `tests/tooling/checkpaths-lint.spec.luau` | `.trackers/z-nile/issues/active/d0511/d0511.md:35` | `.trackers/z-nile/issues/active/d0511/check.sh:12` (`z-nile/tests/tooling/checkpaths-lint.spec.luau:287`) | `z-nile/engine/checkpaths.luau:819-825` |

## Source files

| file | claims |
|---|---|
| z-nile/engine/checkpaths.luau | d0511:P1, d0511:S1, d0511:AC1 |
