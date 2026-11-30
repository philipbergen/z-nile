#!/usr/bin/env bash
# Acceptance checks for c0474. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0474 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0474"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: no [clis.*] or [roles.*] entry in root .models.toml holds xhigh, and claude ultra plus idea-challenge, design-challenge and final-review set effort = high" lune run tests/run -- "$A/zero-xhigh.spec.luau"
check "AC2: [clis.agy] and [clis.agy.review] set the cost-optimal Gemini lineup and every same-risk writer/review pair on agy resolves same-model=no" lune run tests/run -- "$A/agy-lineup.spec.luau"
check "AC3: [activities.idea], [activities.idea-challenge], [activities.design].normal and [activities.final-review].max_tokens match the new tiers, caps and deliverers with no tier added or removed" lune run tests/run -- "$A/activities-caps.spec.luau"
check "AC4: root-5e8f5eaa4.models.toml and models-pin.expected.txt stay frozen, models-pin-agy-ultra.expected.txt matches the new root table, and restoring only c0474's keys reproduces models-pin.expected.txt" lune run tests/run -- "$A/pin-scope.spec.luau"
check "AC5: models-review-table.spec.luau asserts zero xhigh and same-model=no, and both models-review-table.spec.luau and models-pin.spec.luau pass" lune run tests/run -- "$A/review-table-checks.spec.luau" tests/tooling/models-review-table.spec.luau tests/tooling/models-pin.spec.luau

finish
