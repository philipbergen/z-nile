#!/usr/bin/env bash
# Acceptance checks for c0204. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0204 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0204"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: Ghosts/Rng.luau and Park-Miller math are deleted from Logic, draw/draws are injected, and Sessions.luau wires Arcade Rng" lune run tests/run -- "$A/rng.spec.luau"
check "AC2: duplicate generic helpers are deleted from Pad, Touch and View, Touch.track injects Pad.steer, and Pickman-specific maps and point remain" lune run tests/run -- "$A/logic.spec.luau"
check "AC3: built place mounts Arcade Rng/Pad/Touch/Look, all seven adapters require them, Ghosts.Rng is absent, and architecture.md records c0204" lune run tests/run -- "$A/adapters.spec.luau"
check "AC4: Logic stays engine-free, every require resolves, Logic stays inside its home, every dependency is declared, and every feature has unit specs" lune run tests/run -- tests/meta/architecture.spec.luau
check "AC5: updated unit, place and scenario specs pass on the new draw/steer/look wiring" lune run tests/run -- tests/unit/Ghosts tests/unit/Blaster tests/unit/Picks tests/unit/Session tests/unit/Pad tests/unit/Touch tests/unit/View tests/place/camera-pad.spec.luau tests/place/sticks-pads.spec.luau tests/place/touch-adapters.spec.luau tests/place/hud-shots.spec.luau tests/place/decline-during-revive.spec.luau tests/scenario/session-walk.spec.luau

finish
