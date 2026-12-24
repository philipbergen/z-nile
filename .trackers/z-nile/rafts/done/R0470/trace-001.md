# Trace: R0470

Commit: 04cd48bbe88d66628410182ea27ba6ffa141121f

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0764:P1: Allow `mktemp -d "${TMPDIR:-/tmp}/zn-plan.XXXXXX"` in `ALLOWED["z-nile/check.sh"]` inside promoted spec `z-nile/tests/acceptance/c0194/callers.spec.luau` so `d0724` can allocate a throwaway temp build/cache directory for `z-nile/check.sh --plan` without writing `<repo>/.cache` or `<scratch>/{tmp,go-build}`. Approved by owner ruling on d0724 Q1-1 (2026-12-24). | .trackers/z-nile/issues/active/c0764/c0764.md:49 | .trackers/z-nile/issues/active/c0764/check.sh:37 | none |
| c0764:AC1: `ALLOWED["z-nile/check.sh"]` in `z-nile/tests/acceptance/c0194/callers.spec.luau` allows `mktemp -d "${TMPDIR:-/tmp}/zn-plan.XXXXXX"` with a non-empty reason, keeps the four existing `ALLOWED["z-nile/check.sh"]` entries intact, adds no other entry to `ALLOWED["z-nile/check.sh"]`, and does not add `zn-plan.XXXXXX` to any other `ALLOWED` entry. | .trackers/z-nile/issues/active/c0764/c0764.md:44 | .trackers/z-nile/issues/active/c0764/check.sh:37 | none |
| c0764:AC2: `z-nile/tests/acceptance/c0194/callers.spec.luau` passes `stylua --check`, `selene --quiet`, and `ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0194/callers.spec.luau`. | .trackers/z-nile/issues/active/c0764/c0764.md:69 | .trackers/z-nile/issues/active/c0764/check.sh:39 | none |

## Source files

| file | claims |
|---|---|
