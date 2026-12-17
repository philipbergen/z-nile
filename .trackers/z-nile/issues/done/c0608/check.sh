#!/usr/bin/env bash
# Acceptance checks for c0608. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home

# The promoted spec runs from its own home (z-nile), by its repository path.
check "AC1: the outermost block's bounded self-wrap line is exactly the pinned form, or the same form with --own-status before or after --time 3600" lune run tests/run -- "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/tests/acceptance/c0545/concurrency.spec.luau"

finish
