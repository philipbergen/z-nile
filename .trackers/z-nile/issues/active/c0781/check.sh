#!/usr/bin/env bash
# Acceptance checks for c0781. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
FENCE="$PWD/lib/fence.sh"

run_ac1() {
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off ZN_ROOT="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -timeout 600s "$PWD/../tests/acceptance/c0766/narrow_contract_test.go")
}

check "AC1: tests/acceptance/c0766/narrow_contract_test.go passes against both 5-section and narrowed contractHeads declarations" \
  run_ac1

finish
