#!/usr/bin/env bash
# Acceptance checks for c0650. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0650 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0650"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: the 31 files (the 29 server, paid-play, hiscores and travel specs, tests/place/main-walls.spec.luau and tests/lib/fakeengine.luau) are exactly the reviewed narrowing, each pinned whole with the chained digests of c0128, c0164, c0200 and c0380 moved with it, each narrowed from the text prep read, and the branch changes no product code" lune run tests/run -- "$A/pinned.spec.luau"
check "AC2: tests/lib/layout.luau reads Pickman's layout once and refuses a half-moved tree, its stub helpers nest and start only in the namespaced layout, the fake engine follows the built place's own Logic root and remotes and refuses both roots, and pickman-test names the helper" lune run tests/run -- "$A/helpers.spec.luau"
check "AC3: on today's layout every narrowed spec, the place spec, c0128's guards and titles and the fake engine's place specs pass" lune run tests/run -- tests/acceptance/c0128/golden.spec.luau tests/acceptance/c0128/guards.spec.luau tests/acceptance/c0128/titles.spec.luau tests/acceptance/c0129/submits.spec.luau tests/acceptance/c0164/walls.spec.luau tests/acceptance/c0200/adapters.spec.luau tests/acceptance/c0200/narrowed.spec.luau tests/acceptance/c0200/place.spec.luau tests/acceptance/c0202/arrival.spec.luau tests/acceptance/c0202/clients.spec.luau tests/acceptance/c0202/lobby.spec.luau tests/acceptance/c0202/offer.spec.luau tests/acceptance/c0202/place.spec.luau tests/acceptance/c0202/records.spec.luau tests/acceptance/c0202/status.spec.luau tests/acceptance/c0380/narrowed.spec.luau tests/acceptance/d0124/adapters.spec.luau tests/acceptance/f0024/adapter.spec.luau tests/acceptance/f0025/sessions.spec.luau tests/acceptance/f0026/adapters.spec.luau tests/acceptance/f0061/lobby-place.spec.luau tests/acceptance/f0065/client.spec.luau tests/acceptance/f0065/place.spec.luau tests/acceptance/f0065/returns.spec.luau tests/acceptance/f0065/run.spec.luau tests/acceptance/f0065/sessions.spec.luau tests/acceptance/f0126/views.spec.luau tests/acceptance/f0145/clients.spec.luau tests/acceptance/f0145/place.spec.luau tests/acceptance/f0145/runs.spec.luau tests/acceptance/f0148/adapters.spec.luau tests/place/main-walls.spec.luau tests/place/fakeengine-paths.spec.luau tests/place/fakeengine-attributes.spec.luau
check "AC4: on f0568's namespaced layout (its two experiment patches applied in a fixture, or in place once f0568 has landed) the same specs and this ticket's helper spec pass" lune run "$A/namespaced.luau" -- "$ZN_ROOT"

finish
