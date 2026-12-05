#!/usr/bin/env bash
# Acceptance checks for c0466. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0466 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0466"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: the skip rule matches a round's key before any reading notes, in any writer's rows, per phase and raft" lune run tests/run -- "$A/autospend.spec.luau"
check "AC2: a raft round's row subject carries the raft id from every source (automatic, typed, dispatcher)" lune run tests/run -- "$A/autospend.spec.luau"
check "AC3: each row's span runs from the item's last mark; no mark leaves the cells unmeasured" lune run tests/run -- "$A/autospend.spec.luau"
check "AC4: the skills no longer tell an agent to type spend at the five points" lune run tests/run -- "$A/docs.spec.luau"
check "AC5: finish runs the static gate then the guard specs, stops at the first failure and names it" lune run tests/run -- "$A/preflight.spec.luau"
check "AC6: the pure rules are called where the Design says: finish, land, status, model, spend and the dispatcher" lune run tests/run -- "$A/wiring.spec.luau"

finish
