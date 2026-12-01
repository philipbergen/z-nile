#!/usr/bin/env bash
# Acceptance checks for c0492. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0492 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0492"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: [clis.agy].xlight is gemini-4-hydrogen-medium and [clis.agy.review].heavy is gemini-4-carbon-medium in root .models.toml, no other agy or non-agy entry changes, and root .models.toml stays xhigh-free" lune run tests/run -- "$A/agy-config.spec.luau"
check "AC2: ./zn model resolves agy xlight to gemini-4-hydrogen-medium and review.heavy to gemini-4-carbon-medium, preserves unchanged agy and non-agy resolutions, and rejects retired flash-high and argon-high" lune run tests/run -- "$A/agy-model-cli.spec.luau"
check "AC3: root .models.toml header comment and zz-rules/SKILL.md state the updated agy lineup and drop retired Gemini 3.8 Flash and Gemini 4 Argon wording" lune run tests/run -- "$A/docs-wording.spec.luau"
check "AC4: models-pin-agy-ultra.expected.txt reflects the new agy lineup while frozen pins stay untouched, and all updated tooling and overridden promoted specs pass" lune run tests/run -- "$A/pin-fixture.spec.luau" tests/tooling/models-review-table.spec.luau tests/tooling/models-pin.spec.luau tests/tooling/models-activities.spec.luau tests/tooling/model-cmd.spec.luau tests/tooling/work-can.spec.luau tests/acceptance/c0474/agy-lineup.spec.luau tests/acceptance/c0474/pin-scope.spec.luau tests/acceptance/c0474/zero-xhigh.spec.luau tests/acceptance/f0459/lineup.spec.luau tests/acceptance/f0459/modelguard.spec.luau tests/acceptance/f0459/delegation-docs.spec.luau

finish
