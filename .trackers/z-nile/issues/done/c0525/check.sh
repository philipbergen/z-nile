#!/usr/bin/env bash
# Acceptance checks for c0525. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0525 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0525"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
# check "AC1: <statement>" lune run tests/run -- "$A/<name>.spec.luau"
check "AC1: tests/acceptance/f0399/land.spec.luau passes" lune run tests/run -- tests/acceptance/f0399/land.spec.luau
check "AC2: tests/acceptance/f0465/rework-code.spec.luau passes" lune run tests/run -- tests/acceptance/f0465/rework-code.spec.luau

finish
