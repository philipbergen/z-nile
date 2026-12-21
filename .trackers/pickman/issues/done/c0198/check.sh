#!/usr/bin/env bash
# Acceptance checks for c0198. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0198 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0198"

check "AC1: Pickman's Logic/Hiscores, HiscoreStore and unit/Hiscores are deleted, architecture.md updated, and both places map arcade" lune run tests/run -- "$A/place.spec.luau"
check "AC2: Submits, Ranks and lobby/server/Boards wire arcade Boards with prefix \"\" and HiscoreGames.pickman" lune run tests/run -- "$A/adapters.spec.luau"
check "AC3: all 30 narrowed promoted specs match their reviewed whole-file digests" lune run tests/run -- "$A/narrowed.spec.luau"
check "AC4: meta architecture and fence specs pass with arcade Hiscores and Boards" lune run tests/run -- tests/meta/architecture.spec.luau tests/meta/fence.spec.luau
check "AC5: c0128 guards and titles pass on the narrowed hiscore adapter specs" lune run tests/run -- tests/acceptance/c0128/guards.spec.luau tests/acceptance/c0128/titles.spec.luau

finish
