#!/usr/bin/env bash
# Acceptance checks for f0213. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0213 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0213"

check "AC1: SnakeView projects coords, yaw, interpolation, colours, head visibility, minimap, HUD, and boost FOV" lune run tests/run -- "$A/view.spec.luau"
check "AC2: Input maps and arcade Pad/Touch/Look cores cover keyboard, gamepad, touch, 120 ms turn, and priority 2500" lune run tests/run -- "$A/input.spec.luau"
check "AC3: SnakeSession runs isolated solo World, validates intents, rate-limits without blocking boost release, clamps dt, and throttles snapshots" lune run tests/run -- "$A/session.spec.luau"
check "AC4: Namespaced project files, shared-place mounting, lazy loaders, server start(context)/Sessions, client adapters, and bootstraps match contract" lune run tests/run -- "$A/adapters.spec.luau"

finish
