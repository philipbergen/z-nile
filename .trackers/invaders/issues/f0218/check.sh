#!/usr/bin/env bash
# Acceptance checks for f0218. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0218 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0218"

check "AC1: CannonInput maps keyboard, gamepad, and touch LEFT/RIGHT/FIRE below TestPurchase priority" lune run tests/run -- "$A/input.spec.luau"
check "AC2: FieldRadar projects 2-D field to 3-D camera and top-down radar with full width in view" lune run tests/run -- "$A/radar.spec.luau"
check "AC3: BeatCue drives the 4-note march beat speeding up as the formation thins and rule cues" lune run tests/run -- "$A/beat.spec.luau"
check "AC4: CannonSnapshot packs grids compactly and transforms pair snapshots to viewer frame" lune run tests/run -- "$A/snapshot.spec.luau"
check "AC5: CannonSession steps solo and pair at 60 Hz with caps, ghost-free start, and FlyOff retire" lune run tests/run -- "$A/session.spec.luau"
check "AC6: Server entry wires Receipts, Wallet.arrive, Studio guard, admission gates, and retire" lune run tests/run -- "$A/server.spec.luau"
check "AC7: Client adapters boot TestPurchase, bind below priority 3000, and pool 3-D parts" lune run tests/run -- "$A/client.spec.luau"
check "AC8: Invaders namespaces default.project.json, mounts in portal/games.project.json, and updates docs" lune run tests/run -- "$A/place.spec.luau"
check "AC9: Meta architecture, home, and place library specs pass across invaders and portal" bash -euo pipefail -c 'lune run tests/run -- tests/meta/architecture.spec.luau tests/meta/home.spec.luau tests/place/library.spec.luau && (cd ../portal && lune run tests/run -- tests/acceptance/f0550/place.spec.luau tests/meta/home.spec.luau)'

finish
