#!/usr/bin/env bash
# Acceptance checks for c0559. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0559 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0559"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: the three narrowed portal specs are exactly the pinned digests and their owners' check.sh still run them" \
	lune run tests/run -- "$A/narrowed.spec.luau"
check "AC2: the narrowed f0205 games.spec, f0205 server.spec and f0208 server.spec pass on today's portal" \
	lune run tests/run -- tests/acceptance/f0205/games.spec.luau tests/acceptance/f0205/server.spec.luau tests/acceptance/f0208/server.spec.luau
check "AC3: f0205 and f0208 acceptance checks still pass" \
	bash -c 'bash "$("$ZN_ROOT/zn" find f0205)/check.sh" && bash "$("$ZN_ROOT/zn" find f0208)/check.sh"'

finish
