#!/usr/bin/env bash
# Acceptance checks for c0210. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (portal/)
# sequestered specs: here before `./zn done`, promoted to portal/tests/acceptance/c0210 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0210"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: portal/experience.json lists arcade's two places once each, Games reading ROBLOX_BETA_GAME_PLACE_ID (the variable Beta has) then ROBLOX_BETA_GAMES_PLACE_ID and publishing portal/games.project.json, Portal reading ROBLOX_BETA_PLACE_ID alone, the outputs version and lobby_version kept; its one reader refuses every ambiguous or unsafe manifest (a repeated key anywhere, any backslash escape, one project under two builds, a reserved attribute), naming the rule" \
	lune run tests/run -- "$A/manifest.spec.luau"
check "AC2: the plan: not configured is no plan; a place whose variable is unset or empty is skipped by name and told 0; the game place first, the start place last; every published place told both place ids, GamesHosted (the game table's games its place's project mounts), paid play's test mode with every product id 0 and its build's extra ids; the game place's id from either of its two variables; bad ids, disagreeing variables and two places with one id refused, naming the variables and never the key" \
	lune run tests/run -- "$A/plan.spec.luau"
check "AC3: deploy-beta over a fixture experience: every place whose variable is set built, then published game place first and start place last, each built place carrying its attributes, GamesHosted included; an unset place not built; a build failure or a bad id stops every publish; a refused publish names what went out and writes no version; no run leaves its scratch folder; a missing or broken manifest fails; not configured skips green" \
	lune run tests/run -- "$A/deploy.spec.luau"
check "AC4: with the checked-in manifest and the real projects, the shared game place goes first to its id from portal/games.project.json, told both place ids, GamesHosted and no GamePlaceId, its version as version, and --place Games (and runtime-test without --place) runs its runtime scripts there" \
	lune run tests/run -- "$A/games.spec.luau"
check "AC5: runtime-test --place <name>: usage and unknown names (the old Pickman and --lobby included) exit 2; not configured, an unpublished place and a place with no runtime folder skip green; given files run at that place's id; with none, its build's runtime folder in order; the game place without --place; a failing script, a bad id or a missing manifest fail" \
	lune run tests/run -- "$A/runtime.spec.luau"
check "AC6: deploy.yml runs lune run scripts/deploy-beta from portal/ with exactly the key, the universe and every variable of the manifest, and still comments the game place's version; deploy-live.yml runs the moved live scripts from pickman/" \
	lune run tests/run -- "$A/workflow.spec.luau"
check "AC7: the deploy is in portal/scripts and pickman/scripts keeps no Luau; every require there resolves; @portal_scripts and @pickman_scripts reach it from portal and pickman; zz-rules, SETUP.md, pickman-test, portal-test and the architecture say portal/, the two places and --place" \
	lune run tests/run -- "$A/layout.spec.luau"
check "AC8: every build of the checked-in manifest builds with the real Rojo from portal/ with every attribute the plan gives it, typed, and the checked-in project files unchanged" \
	lune run tests/run -- "$A/build.spec.luau"
# the Overrides' promoted specs, each from its own home (pickman's and z-nile's); z-nile's Luau suite is suspended
# (zz-test, c0581), so its unchanged specs run only with ZN_LUAU_SPECS=run (z-design lesson guards-name-slow-tier-specs)
overrides() {
	local p="$ZN_ROOT/pickman/tests/acceptance" z="$ZN_ROOT/z-nile/tests/acceptance"
	(cd "$ZN_ROOT/pickman" && lune run tests/run -- "$p"/c0003/*.spec.luau "$p"/c0015/*.spec.luau "$p"/c0051/*.spec.luau \
		"$p"/c0064/*.spec.luau "$p"/f0169/*.spec.luau) || return 1
	(cd "$ZN_ROOT/z-nile" && ZN_LUAU_SPECS=run lune run tests/run -- "$z"/c0120/ci.spec.luau "$z"/c0120/layout.spec.luau \
		"$z"/c0120/docs.spec.luau "$z"/c0120/graph-homes.spec.luau "$z"/c0172/*.spec.luau "$z"/c0193/tree.spec.luau \
		"$z"/c0194/callers.spec.luau "$z"/c0557/game-decouple.spec.luau "$z"/c0557/overrides-pinned.spec.luau) || return 1
}
check "AC9: the deploy area's promoted specs, as this issue changes them (its Overrides), f0169's and c0194's included, c0193's loops lint and c0557's decoupling pass from their homes" overrides
check "AC10: until f0187, the shared game place is told LobbyPlaceId, the start place's id (f0187's chore removes this check)" \
	lune run tests/run -- "$A/way-back.spec.luau"
check "AC11: until f0209, the start place publishes pickman's lobby after the game place, told GamePlaceId, the output exactly version and lobby_version, and --place Portal runs the lobby's runtime scripts there (f0209's chore removes this check)" \
	lune run tests/run -- "$A/lobby-start.spec.luau"
echo "AC12 reads origin's main from: $(git ls-remote --get-url origin)" # the URL it will resolve (a redirect is detected here, not prevented)
check "AC12: each test file this issue overrides is the merge base's file plus the reviewed hunks (overrides.patch) and nothing else, and no other test file changes but watch files and the game place's runtime scripts (fails closed)" \
	bash "$A/overrides.sh"

finish
