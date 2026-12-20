#!/usr/bin/env bash
# Acceptance checks for c0599. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0599 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0599"

ac4() {
  ZN_LUAU_SPECS=run lune run tests/run -- \
    tests/acceptance/c0560/docs.spec.luau \
    tests/acceptance/c0560/hook.spec.luau \
    tests/acceptance/c0560/poll-fixture.spec.luau \
    tests/acceptance/c0585/docs.spec.luau \
    tests/acceptance/c0585/monitor.spec.luau \
    tests/acceptance/c0524/overrides-guard.spec.luau
}

check "AC1: c0560 docs, hook, and poll-fixture specs accept both inline bash and ./zn approve --wait under whole-file pins" \
  lune run tests/run -- "$A/c0560-narrow.spec.luau"
check "AC2: c0585 docs and monitor specs accept both inline bash and ./zn approve --wait under whole-file pins" \
  lune run tests/run -- "$A/c0585-narrow.spec.luau"
check "AC3: only the five declared c0560/c0585 promoted specs change; docs and runtime stay untouched" \
  lune run tests/run -- "$A/scope.spec.luau"
check "AC4: all five narrowed specs and c0524 overrides guard pass live" ac4

finish
