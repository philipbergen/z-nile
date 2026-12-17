#!/usr/bin/env bash
# Acceptance checks for c0635. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0635 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0635"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: c0117/dispatch-cli.spec.luau and c0282/dispatch.spec.luau match the whole-file narrowed pins with zero undeclared promoted-spec or runtime edits" \
	lune run tests/run -- "$A/narrowed.spec.luau"
check "AC2: the narrowed c0117/dispatch-cli.spec.luau and c0282/dispatch.spec.luau pass on today's dispatcher" \
	lune run tests/run -- tests/acceptance/c0117/dispatch-cli.spec.luau tests/acceptance/c0282/dispatch.spec.luau

finish
