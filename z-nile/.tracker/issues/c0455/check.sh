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
check "AC10: no existing harvest.md is edited by this change" bash -c '[[ -z "$(git diff --name-only --diff-filter=M origin/main...HEAD | grep -E "(^|/)harvest\.md$" | grep -vE "/c0455/harvest\.md$")" ]]'

finish
