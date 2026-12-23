#!/usr/bin/env bash
# Acceptance checks for f0187. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0187 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0187"

check "AC1: Flow.PROMPT names the portal in place of the lobby and preserves overlay tap/cursor rules" \
  lune run tests/run -- "$A/flow.spec.luau"
check "AC2: pickman/default.project.json and portal/games.project.json define ToPortal/PortalStatus remotes and PortalPlaceId = 0 without Lobby* or PlayAgain" \
  lune run tests/run -- "$A/places.spec.luau"
check "AC3: Returns, FlowView and Continues use PortalPlaceId, ToPortal, PortalStatus and portal wording, and Returns teleports only to PortalPlaceId" \
  lune run tests/run -- "$A/adapters.spec.luau"
check "AC4: Pickman and portal return, hosting and meta checks pass (c0737-narrowed f0065/c0202/f0568 specs, f0550/place, and architecture/home meta)" \
  bash -c 'lune run tests/run -- tests/acceptance/f0065/client.spec.luau tests/acceptance/f0065/place.spec.luau tests/acceptance/f0065/results.spec.luau tests/acceptance/f0065/returns.spec.luau tests/acceptance/f0065/run.spec.luau tests/acceptance/f0065/sessions.spec.luau tests/acceptance/c0202/arrival.spec.luau tests/acceptance/c0202/status.spec.luau tests/acceptance/f0568/place.spec.luau tests/acceptance/f0568/hosted.spec.luau tests/acceptance/f0568/server.spec.luau tests/meta/architecture.spec.luau tests/meta/home.spec.luau && (cd "$ZN_ROOT/portal" && lune run tests/run -- tests/acceptance/f0550/place.spec.luau tests/meta/architecture.spec.luau tests/meta/home.spec.luau)'

finish
