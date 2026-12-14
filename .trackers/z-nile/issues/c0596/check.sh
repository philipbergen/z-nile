#!/usr/bin/env bash
# Acceptance checks for c0596. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0596 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0596"

# Runs the named cases (ACn prefixes) of one promoted node test file against the app, as the gate's app stage does.
# Usage: cases <file> <ACn>...
cases() {
  local file=$1; shift
  local pat; pat=$(IFS='|'; echo "$*")
  ZN_APP_DIR="$PWD/app" node --test --test-name-pattern "^($pat):" "$file"
}

check "AC1: surfaces.test.mjs cases AC1, AC2 and AC11 pass on the app, with the registry's counts and owners read from the page (R1, R3, R4)" \
  cases "$PWD/tests/acceptance/f0578/surfaces.test.mjs" AC1 AC2 AC11
check "AC2: live-table.test.mjs cases AC3, AC5 and AC7 pass on the app, with the live table and the N/M counts read at run time (R5, R6)" \
  cases "$PWD/tests/acceptance/f0578/live-table.test.mjs" AC3 AC5 AC7
check "AC3: gate-checks.test.mjs cases AC8 and AC13 pass on the app, and their fixture creates an owner folder for every registry owner (R2)" \
  cases "$PWD/tests/acceptance/f0578/gate-checks.test.mjs" AC8 AC13
check "AC4: every case of every f0578 spec passes on the app, and the f0579 and f0580 node specs pass (R7, R8)" \
  bash -c 'ZN_APP_DIR="$PWD/app" node --test "$PWD"/tests/acceptance/f0578/*.test.mjs "$PWD"/tests/acceptance/f0579/*.test.mjs "$PWD"/tests/acceptance/f0580/*.test.mjs'

finish
