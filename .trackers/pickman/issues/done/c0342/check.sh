#!/usr/bin/env bash
# Acceptance checks for c0342. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0342"

check "AC1: speeds.spec removes pre-f0147 shims, loops player speed to ramp top, and c0177 narrowed.spec asserts guard count 0" lune run tests/run -- "$A/cleaned.spec.luau"
check "AC2: tests/acceptance/f0125/speeds.spec.luau passes" lune run tests/run -- tests/acceptance/f0125/speeds.spec.luau
check "AC3: tests/acceptance/c0177/narrowed.spec.luau passes" lune run tests/run -- tests/acceptance/c0177/narrowed.spec.luau

finish
