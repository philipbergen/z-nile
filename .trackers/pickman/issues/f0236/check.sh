#!/usr/bin/env bash
# Acceptance checks for f0236. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0236 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0236"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: View.PILL_GLOW and View.pillGlowRegions group only regular pellets into 7x7-tile symmetric flat horizontal slabs just over the walls, distinct in colour and shape from f0235's beacons, walls, ghosts, danger ring and blaster cyan, and visible across the classic maze" lune run tests/run -- "$A/glow.spec.luau"
check "AC2: View.pillGlows returns 1 when not elevated, empty, zero-slot or strictly inside the padded footprint, treats nil/non-finite poses as inside none and missing entries as absent, ignores power pellets, and dims linearly with remaining regular-pellet share" lune run tests/run -- "$A/rule.spec.luau"
check "AC3: PelletView builds a sibling PillGlows model with hidden neon non-colliding non-pulsing PillGlow slabs in View.PILL_GLOW.color, applies View.pillGlows each frame, dims and restores with regular pellets, hides inside the padded edge, skips unchanged writes, leaves pellets and beacons untouched, and lights rebuilt mazes" lune run tests/run -- "$A/pellets.spec.luau"
check "AC4: PelletView uses View.pillGlowRegions, View.pillGlows and View.PILL_GLOW, keeps f0109's COLOR declaration and f0235's start(eye, pose) contract, reads no camera, keeps no hop and sends nothing" lune run tests/run -- "$A/place.spec.luau"
check "AC5: Logic stays engine-free and every dependency is declared" lune run tests/run -- tests/meta/architecture.spec.luau
check "AC6: game-design.md has one (prep) Regular pill glows bullet for f0236 after Power pellet beacons (f0235) with its purpose, numbers, distinctness, airborne-only rule, dimming, clearance and pellets-back restoration; architecture.md's View row names f0236" lune run tests/run -- "$A/docs.spec.luau"

finish
