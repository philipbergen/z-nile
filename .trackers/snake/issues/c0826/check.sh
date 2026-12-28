#!/usr/bin/env bash
# Acceptance checks for c0826. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0826 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0826"

check "AC1: f0213 adapters.spec.luau passes when Server.start accepts mode=arena without throwing" lune run tests/run -- "$A/arena-allowed.spec.luau"
check "AC2: f0213 adapters.spec.luau still fails when Server.start accepts mode=bogus without throwing" lune run tests/run -- "$A/bogus-rejected.spec.luau"
check "AC3: f0213 adapters.spec.luau passes in full via tests/run" lune run tests/run -- tests/acceptance/f0213/adapters.spec.luau

finish
