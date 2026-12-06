#!/usr/bin/env bash
# Acceptance checks for f0207. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0207 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0207"

check "AC1: pure Logic/Card timer rules: countdown formatting, remaining, at, due, badge with stacked sale and timer, states and parse wait validation, answer nextFree lifecycle, BADGE_SPLIT, and >= 12 px readability on every screen" lune run tests/run -- "$A/timer.spec.luau"
check "AC2: server adapter Cards.luau on a stub server: per-player relative wait seconds from PaidPlay.status.nextFree, recomputed as os.time() advances, flips to free at nextFree, keeps nextFree on first busy, clears wait on failure, isolates players" lune run tests/run -- "$A/server.spec.luau"
check "AC3: client adapter CarouselView.luau on a stub client: Badge.Timer layout split and restore, Next free game in mm:ss rendering, monotonic os.clock() ticking on RenderStepped, flip to FREE GAME READY at zero, one coalesced re-ask per expiry, fresh anchor on new answer" lune run tests/run -- "$A/client.spec.luau"
check "AC4: Card has unit specs and Logic stays engine-free with declared dependencies" bash -c 'test -d tests/unit/Card && lune run tests/run -- tests/meta/architecture.spec.luau'

finish
