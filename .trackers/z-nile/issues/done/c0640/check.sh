#!/usr/bin/env bash
# Acceptance checks for c0640. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home

check "AC1: z-nile/tests/tooling/grok-xlight.spec.luau" lune run tests/run -- "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/tests/tooling/grok-xlight.spec.luau"

finish
