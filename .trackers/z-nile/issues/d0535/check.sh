#!/usr/bin/env bash
# Acceptance checks for d0535. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0535 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0535"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: done gates the done tree's own changes, never main's since the fork base" lune run tests/run -- "$A/done-own-diff.spec.luau"
check "AC2: bounded --own-status keeps a failing status 1 as the command's own" lune run tests/run -- "$A/bounded-own-status.spec.luau"
check "AC3: the gate, the spec runner and the watch net pass --own-status" lune run tests/run -- "$A/own-status-callers.spec.luau"
check "AC4: a failing spec run names each failing spec file before its summary" lune run tests/run -- "$A/runner-failed-recap.spec.luau"
check "AC5: zz-test and zz-execute document the change" lune run tests/run -- "$A/docs.spec.luau"

finish
