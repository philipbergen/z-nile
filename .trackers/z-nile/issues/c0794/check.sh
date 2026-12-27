#!/usr/bin/env bash
# Acceptance checks for c0794. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0794 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0794"

check "AC1: z-nile/tests/acceptance/c0316/c0316_test.go passes TestC0316AC4_GatesAndTrace with c0020 chore fixture" bash -c 'pickman_signal_jail -- go test -v -run TestC0316AC4_GatesAndTrace ./tests/acceptance/c0316'

finish
