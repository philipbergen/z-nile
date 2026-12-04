#!/usr/bin/env bash
# Acceptance checks for c0500. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0500 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0500"

check "AC1: the 6 promoted acceptance specs pass on real and swapped root .models.toml and fail on broken invariants" lune run tests/run -- "$A/promoted-specs.spec.luau"
check "AC2: the 6 tooling specs pass on real and swapped root .models.toml and fail on broken invariants" lune run tests/run -- "$A/tooling-specs.spec.luau"
check "AC3: editing only .models.toml to an independent lineup passes all 12 specs while preserving isolated fixtures" lune run tests/run -- "$A/isolated-pins.spec.luau"

finish
