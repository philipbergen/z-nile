#!/usr/bin/env bash
# Acceptance checks for f0219. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0219 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0219"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: RunEnd offers a 10 s revive on lives and invasion game over, holds pre-arrival deaths, bounds receipt wait to 30 s, and emits Submit/Retire idempotently" lune run tests/run -- "$A/offer.spec.luau"
check "AC2: RunEnd validates snapshots, emits JSON-safe views, formats offerPrice/rankText, rejects unknown modes, and aligns with arcade constants" lune run tests/run -- "$A/boards.spec.luau"
check "AC3: Server and client adapters pass yielding stub-engine specs (Revives, Submits, Ranks, Returns, OfferView, ReturnView) with admission guards and TestPurchase priority" lune run tests/run -- "$A/server.spec.luau" "$A/client.spec.luau"
check "AC4: Invaders architecture.md lists Logic/RunEnd in Features, Endings coordinates solo/pair end-to-end on the stub engine, and meta/place specs pass" lune run tests/run -- "$A/wiring.spec.luau" tests/meta/architecture.spec.luau tests/place/library.spec.luau

finish