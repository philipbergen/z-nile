#!/usr/bin/env bash
# Acceptance checks for c0721. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0721 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0721"

ac4() {
  ZN_LUAU_SPECS=run lune run tests/run -- \
    tests/acceptance/c0585/monitor.spec.luau \
    tests/acceptance/c0599/c0585-narrow.spec.luau \
    tests/acceptance/c0599/scope.spec.luau \
    tests/acceptance/c0524/overrides-guard.spec.luau
}

check "AC1: runWait invokes compiled zn directly without ZN_LAUNCHER_TOP in an in-repo fixture" \
  lune run tests/run -- "$A/monitor-launcher.spec.luau"
check "AC2: c0585-narrow MON_HUNKS reconstructs monitor.spec.luau byte-for-byte from pre-c0599 base" \
  lune run tests/run -- "$A/c0585-narrow-pin.spec.luau"
check "AC3: only c0585/monitor.spec.luau and c0599/c0585-narrow.spec.luau change" \
  lune run tests/run -- "$A/scope.spec.luau"
check "AC4: live monitor, c0585-narrow, c0599 scope, and c0524 overrides guard pass" ac4

finish
