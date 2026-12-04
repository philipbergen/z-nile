# Trace: R0232

Commit: d87dbfba32d873c3d1610b138399943dee144351

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0503:P1: `z-nile/tests/tooling/restack-guard.spec.luau` and `z-nile/tests/tooling/restack-stray.spec.luau` fail because `checkpaths.lintItem` in `z-nile/engine/checkpaths.luau` rejects negated existence checks (`test ! -f`, `test ! -e`, `[[ ! -f`, `[[ ! -e`) as missing paths, and `z-nile/engine/checkpaths.luau` is missing from `z-nile/tests/tooling/restack-guard.watch.txt` and `z-nile/tests/tooling/restack-stray.watch.txt`. | .trackers/z-nile/issues/active/d0503/d0503.md:31-35 | .trackers/z-nile/issues/active/d0503/check.sh:12, z-nile/tests/tooling/checkpaths-lint.spec.luau:247 :: skips negated -f/-e existence checks while still rejecting non-negated ones | z-nile/engine/checkpaths.luau:819-826 |
| d0503:S1: Update `z-nile/engine/checkpaths.luau` so negated existence checks (`test ! -f`, `test ! -e`, `[[ ! -f`, `[[ ! -e`) are not rejected as missing paths, and add `z-nile/engine/checkpaths.luau` to `z-nile/tests/tooling/restack-guard.watch.txt` and `z-nile/tests/tooling/restack-stray.watch.txt` so both specs pass. | .trackers/z-nile/issues/active/d0503/d0503.md:32-34 | .trackers/z-nile/issues/active/d0503/check.sh:12, z-nile/tests/tooling/checkpaths-lint.spec.luau:247 :: skips negated -f/-e existence checks while still rejecting non-negated ones | z-nile/engine/checkpaths.luau:819-826 |
| d0503:AC1: `tests/tooling/checkpaths-lint.spec.luau` (with `tests/tooling/restack-guard.spec.luau` and `tests/tooling/restack-stray.spec.luau`) passes | .trackers/z-nile/issues/active/d0503/d0503.md:34, .trackers/z-nile/issues/active/d0503/d0503.md:81 | .trackers/z-nile/issues/active/d0503/check.sh:12, z-nile/tests/tooling/checkpaths-lint.spec.luau:247 :: skips negated -f/-e existence checks while still rejecting non-negated ones | z-nile/engine/checkpaths.luau:819-826 |
| d0503:AC2: None. | .trackers/z-nile/issues/active/d0503/d0503.md:83-84 (vacuous: empty Judged list; not a criterion, the tool derives a claim from "None.") | .trackers/z-nile/issues/active/d0503/check.sh:14 (vacuous: empty Judged list; no Judged criterion to test) | z-nile/engine/checkpaths.luau:819 (vacuous: empty Judged list; no Judged criterion to implement) |
| d0503:AC3: None. | .trackers/z-nile/issues/active/d0503/d0503.md:86-87 (vacuous: empty Observed list; not a criterion, the tool derives a claim from "None.") | .trackers/z-nile/issues/active/d0503/check.sh:14 (vacuous: empty Observed list; no Observed criterion to test) | z-nile/engine/checkpaths.luau:819 (vacuous: empty Observed list; no Observed criterion to implement) |

## Source files

| file | claims |
|---|---|
| z-nile/engine/checkpaths.luau | d0503:P1, d0503:S1, d0503:AC1 |

## Non-source stack edits (unit spec and watch files)

- `z-nile/tests/tooling/checkpaths-lint.spec.luau` (`d0503:P1, d0503:S1, d0503:AC1`)
- `z-nile/tests/tooling/restack-guard.watch.txt` (`d0503:P1, d0503:S1, d0503:AC1`)
- `z-nile/tests/tooling/restack-stray.watch.txt` (`d0503:P1, d0503:S1, d0503:AC1`)
