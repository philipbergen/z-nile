#!/usr/bin/env bash
# Acceptance checks for c0783. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0783 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0783"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
# check "AC1: <statement>" lune run tests/run -- "$A/<name>.spec.luau"
check "AC1: go test ./tests/acceptance/c0713 ./tests/acceptance/d0295 ./tests/acceptance/f0339 ./tests/acceptance/f0663 ./tests/acceptance/f0744" bash -c 'cd z-nile/go && go test ../tests/acceptance/c0713 ../tests/acceptance/d0295 ../tests/acceptance/f0339 ../tests/acceptance/f0663 ../tests/acceptance/f0744'

finish
