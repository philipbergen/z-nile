#!/usr/bin/env bash
# Acceptance checks for c0572. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0572 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0572"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: root .models.toml, models.luau, and guardutil/models.go set dispatch stall_seconds = 900 and tool_seconds = 2400 with Go tests passing" lune run tests/run -- "$A/dispatch-timeouts.spec.luau"
check "AC2: overridden promoted specs and models-pin.spec.luau preserve unaffected assertions under whole-file pin checks" lune run tests/run -- "$A/overrides-pinned.spec.luau"
check "AC3: updated promoted specs, models-pin, and c0500 root-model-swap specs pass" lune run tests/run -- tests/acceptance/c0117/models.spec.luau tests/acceptance/c0474/pin-scope.spec.luau tests/tooling/models-pin.spec.luau tests/acceptance/c0500/promoted-specs.spec.luau tests/acceptance/c0500/tooling-specs.spec.luau tests/acceptance/c0500/isolated-pins.spec.luau

finish
