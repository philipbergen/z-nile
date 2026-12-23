#!/usr/bin/env bash
# Acceptance checks for f0209. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (portal/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0209 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0209"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: in portal/experience.json Portal publishes default.project.json with tests/runtime/portal and no extra attribute, no place publishes pickman's lobby, output stays lobby_version, and the two-place plan sends Games first then Portal with GamesPlaceId, PortalPlaceId, GamesHosted and PaidPlay=test." \
	lune run tests/run -- "$A/start.spec.luau"
check "AC2: deploy-beta with the checked-in manifest and real projects publishes Games first and then Portal to ROBLOX_BETA_PLACE_ID, never pickman's lobby, carrying portal's server, GamesPlaceId, PortalPlaceId, GamesHosted and PaidPlay=test, with outputs version and lobby_version and blanked caller env vars." \
	lune run tests/run -- "$A/deploy.spec.luau"
check "AC3: portal/tests/runtime/portal holds a structure check that passes in the published portal, fails in an untold portal, pickman's lobby and Games, and fails naming what changed for each required part; runtime-test --place Portal runs exactly those scripts at place 222." \
	lune run tests/run -- "$A/runtime.spec.luau"
check "AC4: the switch is one line of the manifest (Portal's build), and setting it back to lobby publishes pickman's lobby to the start place told GamePlaceId." \
	lune run tests/run -- "$A/rollback.spec.luau"
check "AC5: SETUP.md, pickman/game-design.md, portal-test and pickman-test document the portal as start place since f0209, the deploy flip proof, one-line rollback and f0209 overrides, portal/tests/runtime/portal and its rename rule." \
	lune run tests/run -- "$A/docs.spec.luau"
# the deploy area's promoted specs, from their homes: c0210's (with lobby-start.spec removed by c0392, which would be
# red here otherwise), and the promoted specs c0210 overrides or guards in pickman and z-nile (matching c0210's AC9 list;
# z-nile's Luau suite is suspended unless ZN_LUAU_SPECS=run).
deploy_area() {
	local p="$ZN_ROOT/pickman/tests/acceptance" z="$ZN_ROOT/z-nile/tests/acceptance"
	(cd "$ZN_ROOT/portal" && lune run tests/run -- "$ZN_ROOT"/portal/tests/acceptance/c0210/*.spec.luau) || return 1
	(cd "$ZN_ROOT/pickman" && lune run tests/run -- "$p"/c0003/*.spec.luau "$p"/c0015/*.spec.luau "$p"/c0051/*.spec.luau "$p"/c0064/*.spec.luau) || return 1
	(cd "$ZN_ROOT/z-nile" && ZN_LUAU_SPECS=run lune run tests/run -- "$z"/c0120/ci.spec.luau "$z"/c0172/*.spec.luau "$z"/c0193/tree.spec.luau "$z"/c0194/callers.spec.luau "$z"/c0557/game-decouple.spec.luau "$z"/c0557/overrides-pinned.spec.luau) || return 1
}
check "AC6: c0210's promoted specs (lobby-start.spec removed by c0392) and the deploy area's promoted specs in pickman and z-nile pass from their homes." deploy_area

finish