#!/usr/bin/env bash
# Acceptance checks for c0637. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0637 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0637"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: the five remaining status/spend specs match their whole-file narrowed pins with zero undeclared promoted-spec or runtime edits" \
	lune run tests/run -- "$A/narrowed.spec.luau"
check "AC2: the five narrowed status/spend specs pass on today's tooling" \
	lune run tests/run -- \
	tests/acceptance/c0522/cmd-dispatch.spec.luau \
	tests/acceptance/c0522/parity-cmds.spec.luau \
	tests/acceptance/c0552/parity-cmds.spec.luau \
	tests/acceptance/c0467/slim-skills.spec.luau \
	tests/acceptance/c0117/docs.spec.luau

finish
