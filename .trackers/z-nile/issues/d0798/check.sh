#!/usr/bin/env bash
# Acceptance checks for d0798. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0798 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0798"

run_ac1() {
  test -z "$(gofmt -l "$A")" || return 1
  ZN_TEST_BIN="$(cd "$PWD/.." && pwd)/zn" pickman_signal_jail -- go test -v -count=1 "$A/d0798_test.go"
}

check "AC1: explicit --model flag takes precedence over measured session model in zn spend" run_ac1

finish