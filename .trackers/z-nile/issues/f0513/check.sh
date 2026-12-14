#!/usr/bin/env bash
# Acceptance checks for f0513. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0513 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0513"

check "AC1: zn idea --check verifies exact verbatim quote anchors and fails closed on invalid quotes or uncovered ask units" lune run tests/run -- "$A/ask-span-idea.spec.luau"
check "AC2: zn trace emits and checks 5-column ask-to-code table for capture: required user tickets" lune run tests/run -- "$A/ask-span-trace.spec.luau"
check "AC3: pre-c0260 and agent-filed tickets keep 4-column trace table and pass without ask anchors" lune run tests/run -- "$A/ask-span-compat.spec.luau"

finish
