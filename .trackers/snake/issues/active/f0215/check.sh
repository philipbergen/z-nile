#!/usr/bin/env bash
# Acceptance checks for f0215. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0215 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0215"

check "AC1: World.revive restores 3 lives keeping score and map, places via safest, and handles full boards and MAP CLEAR" lune run tests/run -- "$A/revive.spec.luau"
check "AC2: World.Offer runs the 10 s solo/arena revive offer, receipt await, refund, leave submit, and overlay text" lune run tests/run -- "$A/offer.spec.luau"
check "AC3: Submits, Revives, Returns, OfferView, and ReturnView wire arcade Boards, Wallet, Receipts, TestPurchase, Places, and Travel" lune run tests/run -- "$A/adapters.spec.luau"
check "AC4: Snake architecture rules hold (strict, pure Logic, no outside-home Logic requires, unit specs)" lune run tests/run -- tests/meta/architecture.spec.luau

finish
