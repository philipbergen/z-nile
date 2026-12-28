#!/usr/bin/env bash
# Acceptance checks for f0222. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0222 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0222"

check "AC1: tiled wrap-around copies at true distance, diagonal tiles, and unwrapped 3-D rock tumble" lune run tests/run -- "$A/tiling.spec.luau"
check "AC2: round top-down radar rotated to ship heading with wrap and clamping" lune run tests/run -- "$A/radar.spec.luau"
check "AC3: rear-danger glow for threats closing from behind across the wrap" lune run tests/run -- "$A/reardanger.spec.luau"
check "AC4: cockpit input mapping for keyboard, gamepad steer.held, all 5 touch buttons, look halves, and TestPurchase priority" lune run tests/run -- "$A/input.spec.luau"
check "AC5: JSON-safe solo and pair snapshots, respawn flicker, wrap-aware interpolation, and isSafe checks" lune run tests/run -- "$A/snapshot.spec.luau"
check "AC6: server session for solo and pair modes, per-seat throttling, coalescing, ghost-free timeout, ready gating, and leave" lune run tests/run -- "$A/session.spec.luau"
check "AC7: namespaced Asteroids layout, portal/games.project.json build & require resolution, and asteroids-arch docs" lune run tests/run -- "$A/place.spec.luau"
check "AC8: architecture rules, deps, strict Luau, zero engine words in Logic, and unit specs" lune run tests/run -- tests/meta/architecture.spec.luau
check "AC9: Asteroids place builds and resolves all DataModel requires" lune run tests/run -- tests/place/library.spec.luau
check "AC10: server entry adapter behavior (load silence, idempotence, Wallet.arrive, early Ready, disconnect guard, bootstrap)" lune run tests/run -- "$A/server.spec.luau"
check "AC11: client entry adapter behavior (load silence, TestPurchase, Ready, change-or-edge Input, Snapshot, bootstrap)" lune run tests/run -- "$A/client.spec.luau"
check "AC12: portal shared-place f0550/place.spec and portal home.spec stay green" bash -c 'cd ../portal && lune run tests/run -- tests/acceptance/f0550/place.spec.luau tests/meta/home.spec.luau'

finish
