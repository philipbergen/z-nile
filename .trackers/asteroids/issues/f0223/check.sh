#!/usr/bin/env bash
# Acceptance checks for f0223. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0223 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0223"

check "AC1: Classic.revive restores lives and preserves score, wave, and field" lune run tests/run -- "$A/classic.spec.luau"
check "AC2: Outcome offer state machine, priorities, text, keys, and Hiscores integration" lune run tests/run -- "$A/outcome.spec.luau"
check "AC3: Submits writes Asteroids runs to Boards via Asteroids.Remotes and notifies ranks" lune run tests/run -- "$A/submits.spec.luau"
check "AC4: Revives handles Wallet, additive Receipts, admission gating, close-before-receipt, and refunds" lune run tests/run -- "$A/revives.spec.luau"
check "AC5: Returns teleports to PortalPlaceId through Travel with admission gating" lune run tests/run -- "$A/returns.spec.luau"
check "AC6: OfferView and ReturnView use Asteroids.Remotes, priorities 2600/2400, and TestPurchase gating" lune run tests/run -- "$A/client.spec.luau"
check "AC7: architecture and library place checks pass" lune run tests/run -- tests/meta/architecture.spec.luau tests/place/library.spec.luau

finish