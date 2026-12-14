#!/usr/bin/env bash
# Acceptance checks for c0558. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0558 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0558"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: the two narrowed f0199 specs are exactly the pinned digests and f0199's check.sh still runs them" \
	lune run tests/run -- "$A/narrowed.spec.luau"
check "AC2: the narrowed places.spec and place.spec pass on today's Places" \
	lune run tests/run -- tests/acceptance/f0199/places.spec.luau tests/acceptance/f0199/place.spec.luau
check "AC3: f0199's acceptance checks still pass" \
	bash "$("$ZN_ROOT/zn" find f0199)/check.sh"

finish
