#!/usr/bin/env bash
# Acceptance checks for d0491. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0491 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0491"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: c0049 spec-isolation and theme-write pass, harvest cites zz-test/spell-shared-cache-names-apart, and lessons check passes" bash -c 'lune run tests/run -- tests/acceptance/c0049/spec-isolation.spec.luau tests/tooling/theme-write.spec.luau && grep -Fq "zz-test/spell-shared-cache-names-apart" "$1/harvest.md" && "$ZN_ROOT/zn" lessons --check' _ "$HERE"

finish
