#!/usr/bin/env bash
# Acceptance checks for c0561. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0561 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0561"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: the narrowed portal server specs match the pinned whole-file digests and their owners' check.sh still run them" \
	lune run tests/run -- "$A/narrowed.spec.luau"
check "AC2: the narrowed f0207 server.spec, f0396 server.spec and duplicate f0396 acceptance/server.spec pass on today's portal" \
	lune run tests/run -- tests/acceptance/f0207/server.spec.luau tests/acceptance/f0396/server.spec.luau tests/acceptance/f0396/acceptance/server.spec.luau
check "AC3: f0207 and f0396 acceptance checks still pass" \
	bash -c 'bash "$("$ZN_ROOT/zn" find f0207)/check.sh" && bash "$("$ZN_ROOT/zn" find f0396)/check.sh"'

finish
