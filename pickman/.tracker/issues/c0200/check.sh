#!/usr/bin/env bash
# Acceptance checks for c0200. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0200 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0200"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: no pickman-only copy of Travel remains: both places have Arcade.Logic.Travel and no Shared.Logic.Travel, all four adapters require arcade Travel, nothing in src names Shared/Logic/Travel or ./Travel, and architecture.md drops Travel" lune run tests/run -- "$A/place.spec.luau"
check "AC2: Lobby and Flow do not require Travel and handle every arcade Travel.Phase identically" lune run tests/run -- "$A/logic.spec.luau"
check "AC3: fakeengine serves arcade Travel, rejects Shared/Logic/Travel, and runs Starts, LobbyView and Returns on arcade Travel" lune run tests/run -- "$A/adapters.spec.luau"
check "AC4: all 15 overridden promoted specs (pinned whole by narrowed.spec), c0128 titles and guards, Lobby layout and decline-during-revive pass" lune run tests/run -- "$A/narrowed.spec.luau" tests/acceptance/f0061/travel.spec.luau tests/acceptance/f0061/lobby-run.spec.luau tests/acceptance/f0061/lobby-place.spec.luau tests/acceptance/f0065/place.spec.luau tests/acceptance/f0026/adapters.spec.luau tests/acceptance/d0124/adapters.spec.luau tests/acceptance/c0128/golden.spec.luau tests/acceptance/c0128/titles.spec.luau tests/acceptance/c0128/guards.spec.luau tests/acceptance/c0380/narrowed.spec.luau tests/acceptance/f0126/views.spec.luau tests/acceptance/f0148/lobby.spec.luau tests/acceptance/c0202/arrival.spec.luau tests/acceptance/c0202/offer.spec.luau tests/acceptance/c0202/lobby.spec.luau tests/acceptance/c0202/records.spec.luau tests/acceptance/c0202/status.spec.luau tests/unit/Lobby/layout.spec.luau tests/place/decline-during-revive.spec.luau
check "AC5: Logic stays engine-free, every require resolves, Logic stays inside its home, every dependency is declared, and every feature has unit specs" lune run tests/run -- tests/meta/architecture.spec.luau

finish
