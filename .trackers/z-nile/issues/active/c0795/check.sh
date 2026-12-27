#!/usr/bin/env bash
# Acceptance checks for c0795. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0795 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0795"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
# check "AC1: <statement>" lune run tests/run -- "$A/<name>.spec.luau"
check "AC1: all five drifted luau specs pass" env ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0248/docs.spec.luau tests/acceptance/d0331/docs.spec.luau tests/acceptance/c0266/docs.spec.luau tests/acceptance/c0523/ready-stop-start.spec.luau tests/acceptance/c0611/go-and-docs.spec.luau

finish
