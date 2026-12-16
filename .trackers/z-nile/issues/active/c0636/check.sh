#!/usr/bin/env bash
# Acceptance checks for c0636. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0636 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0636"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: all nine promoted status/claim/spend specs match their whole-file narrowed pins with zero undeclared promoted-spec or runtime edits" \
	lune run tests/run -- "$A/narrowed.spec.luau"
check "AC2: the nine narrowed promoted status/claim/spend specs pass on today's tooling" \
	lune run tests/run -- \
	tests/acceptance/c0053/commands-claim.spec.luau \
	tests/acceptance/c0053/commands-prep.spec.luau \
	tests/acceptance/c0116/claims.spec.luau \
	tests/acceptance/c0116/docs.spec.luau \
	tests/acceptance/c0116/issue-design.spec.luau \
	tests/acceptance/c0116/plan-cli.spec.luau \
	tests/acceptance/c0116/recombine.spec.luau \
	tests/acceptance/c0522/new-status-close.spec.luau \
	tests/acceptance/c0552/record-spend.spec.luau

finish
