#!/usr/bin/env bash
# Acceptance checks for c0455. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0455 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0455"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: graduated.tsv is the ledger: a ledger id is cited only from its row's items, and its lesson file is gone" lune run tests/run -- "$A/ledger.spec.luau"
check "AC2: legacy-lessons.txt names only lesson files and holds at most 170 lines" lune run tests/run -- "$A/legacy.spec.luau"
check "AC3: a lesson passes only with two citing items, cause: defect d<NNNN> or a legacy line, from: or not" lune run tests/run -- "$A/staging.spec.luau"
check "AC4: recurs: names an earlier one-off or ledger-citing entry in another item" lune run tests/run -- "$A/recurs.spec.luau"
check "AC5: a note can be a one-off" lune run tests/run -- "$A/oneoff.spec.luau"
check "AC6: ./zn lessons --graduate lists the lessons cited by 5 or more different items" lune run tests/run -- "$A/graduate.spec.luau"
check "AC7: the skills make one-off the default and state the new rules" lune run tests/run -- "$A/docs.spec.luau"
check "AC8: on the real tree after the prune, lessons --check passes and no lesson is stranded" lune run tests/run -- "$A/live.spec.luau"
check "AC9: ./zn lessons --check passes through the CLI" ../zn lessons --check
check "AC10: no existing harvest.md is edited, other than c0455's own and its raft's" bash -c 'dir=$(../zn find c0455) && raft=$(sed -n "s/^raft: *//p" "$dir/c0455.md" | head -1) && [[ -n $raft ]] && [[ -z "$(bash "$1" "$(git merge-base origin/main HEAD)" c0455 "$raft")" ]]' _ "$HERE/experiments/harvest-diff.sh"
check "AC11: a tracker fixture inherits neither the real ledger nor the real legacy list" lune run tests/run -- "$A/fixtures.spec.luau"
check "AC12: the prune deleted only lessons with no from: key and one citing item, each with a ledger row, and its own tests pass" bash -c 'lune run tests/run -- "$1/experiments/prune-test.spec.luau" "$1/experiments/harvest.spec.luau" && lune run "$1/experiments/prune-audit.luau" "$(git merge-base origin/main HEAD)"' _ "$HERE"

finish
