#!/usr/bin/env bash
# Acceptance checks for d0595. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0595 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0595"

check "AC1: zz-test line 89 calls watch misses watch-map-miss chores, line 91 keeps its c0266 pin, and c0263/record.spec.luau stays absent" lune run tests/run -- "$A/zz-test-watch-miss.spec.luau"
check "AC2: c0266/docs.spec.luau passes with ZN_LUAU_SPECS=run" env ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0266/docs.spec.luau

finish
