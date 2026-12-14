#!/usr/bin/env bash
# Acceptance checks for c0549. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0549 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0549"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
# The exact claims about the delivered home live here, where they run at done and never again; the promoted specs
# pin the rules (zz-test lesson promoted-specs-pin-rules-not-sets). The home's files are named through $H and the
# sibling through $S, which the path scanners read as no path (zz-test lesson sentences-in-checks-are-grep-patterns).
N=artillery
S="$ZN_ROOT/asteroids"
H="$ZN_ROOT/$N"

ac1() {
	local f
	for f in "$H/.luaurc" "$H/check.sh" "$H/default.project.json" "$H/selene.toml" "$H/stylua.toml" \
		"$H/architecture.md" "$H/game-design.md" "$H/src/client/Main.client.luau" "$H/src/server/Main.server.luau" \
		"$H/src/shared/Logic/.gitkeep" "$H/tests/run.luau" "$H/tests/inputs.tsv" "$H/tests/lib/t.luau" \
		"$H/tests/lib/renamed.luau" "$H/tests/lib/place.luau" "$H/tests/meta/architecture.spec.luau" \
		"$H/tests/meta/fence.spec.luau" "$H/tests/meta/home.spec.luau" "$H/tests/place/library.spec.luau" \
		"$ZN_ROOT/.trackers/$N/issues/active/.gitkeep" "$ZN_ROOT/.trackers/$N/rafts/active/.gitkeep"; do
		[[ -f $f ]] || { echo "missing: $f"; return 1; }
	done
	[[ -x $H/check.sh ]] || { echo "the home's check.sh is not executable"; return 1; }
	grep -qxF -- "exec bash \"\$(dirname \"\$0\")/../z-nile/check.sh\" --project $N \"\$@\"" "$H/check.sh" ||
		{ echo "the home's check.sh does not run the gate for $N"; return 1; }
	for f in "$H/.luaurc" "$H/stylua.toml" "$H/selene.toml" "$H/tests/run.luau" "$H/tests/lib/t.luau" \
		"$H/tests/lib/renamed.luau" "$H/tests/lib/place.luau" "$H/tests/place/library.spec.luau"; do
		diff <(sed "s/asteroids/$N/g" "$S/${f#"$H"/}") "$f" >/dev/null ||
			{ echo "$f is not the sibling's, renamed"; return 1; }
	done
	diff <(sed "s/asteroids/$N/g" "$ZN_ROOT/.trackers/asteroids/.luaurc") "$ZN_ROOT/.trackers/$N/.luaurc" >/dev/null ||
		{ echo "the tracker root's .luaurc is not the sibling's, renamed"; return 1; }
	diff <(sed "s/\"asteroids\"/\"$N\"/" "$S/default.project.json") "$H/default.project.json" ||
		{ echo "the place is not the sibling's under the name $N"; return 1; }
	# no feature yet: Logic holds only its .gitkeep, and the map has one deps block with no edge
	[[ $(ls -A "$H/src/shared/Logic") == .gitkeep ]] || { echo "the home's Logic is not empty"; return 1; }
	awk '/^```deps/ { n++; inb = 1; next } /^```/ { inb = 0 } inb && NF && !/^#/ { e++ } END { exit !(n == 1 && e == 0) }' \
		"$H/architecture.md" || { echo "the home's architecture.md needs one deps block and no edge"; return 1; }
	# nothing of the sibling is left in the copy (its design is the owner's approved text, AC9)
	! grep -rIil --exclude=game-design.md --exclude-dir=.cache -- asteroids "$H" ||
		{ echo "a copied file still names asteroids"; return 1; }
	# the home passes its own gate, run alone from its own check.sh (it runs the home rule, the fence and the place)
	bash "$H/check.sh" --full || { echo "the gate of $N failed"; return 1; }
}
check "AC1: artillery has the home scaffold, copied from asteroids and renamed, with no feature, and passes its own gate" ac1
check "AC2: ./zn check's path lint reads a path under every game home, artillery's included, as a repository path" \
	lune run tests/run -- "$A/pathlint.spec.luau"
check "AC3: the watch map keeps another game home's file in every game home's spec, artillery's included" \
	lune run tests/run -- "$A/watchmap.spec.luau"

ac4() {
	"$ZN_ROOT/zn" skills --check || return 1
	local k
	for k in arch test; do
		[[ -L $ZN_ROOT/.claude/skills/$N-$k ]] || { echo "no link for $N-$k"; return 1; }
		[[ $(readlink "$ZN_ROOT/.claude/skills/$N-$k") == "../../$N/skills/$N-$k" ]] ||
			{ echo "the link for $N-$k points elsewhere"; return 1; }
		grep -qxF -- "name: $N-$k" "$H/skills/$N-$k/SKILL.md" &&
			grep -qxF -- "extends: pickman-$k" "$H/skills/$N-$k/SKILL.md" ||
			{ echo "the frontmatter of $N-$k"; return 1; }
	done
	grep -qF -- 'Read `pickman/skills/pickman-arch/SKILL.md` first' "$H/skills/$N-arch/SKILL.md" &&
		grep -qF -- 'never requires arcade Logic' "$H/skills/$N-arch/SKILL.md" &&
		grep -qF -- '`@game/ReplicatedStorage/Arcade/...`' "$H/skills/$N-arch/SKILL.md" &&
		grep -qF -- 'The server never sends hidden state to a client' "$H/skills/$N-arch/SKILL.md" &&
		grep -qF -- '`pickman/skills/pickman-test/SKILL.md`: read it' "$H/skills/$N-test/SKILL.md" &&
		grep -qF -- "cd $N && lune run tests/run" "$H/skills/$N-test/SKILL.md" || { echo "the text of the skills"; return 1; }
}
check "AC4: artillery-arch and artillery-test are in the home, linked by ./zn skills, extend pickman's and state the leaf, authority and fog rules" ac4

check "AC5: the eight cases that registration alone turns red (the two this chore narrows among them) pass" \
	lune run tests/run -- tests/acceptance/c0111/skill-docs.spec.luau tests/acceptance/c0114/docs.spec.luau \
	tests/acceptance/c0120/docs.spec.luau tests/acceptance/c0114/registry.spec.luau \
	tests/acceptance/c0120/old-roots.spec.luau tests/tooling/light-path.spec.luau

ac6() {
	# AGENTS.md keeps no skill table since c0476: it names the project and its home, and sends every reader to
	# z-nile/README.md, the map, whose skills table names artillery's two skills
	grep -qF -- 'with its home `artillery/` (c0549)' "$ZN_ROOT/AGENTS.md" &&
		grep -qF -- '`z-nile/README.md` is the map' "$ZN_ROOT/AGENTS.md" &&
		grep -qF -- '`asteroids/`) and `artillery/` are Roblox games' "$ZN_ROOT/README.md" &&
		grep -qF -- '`asteroids-arch`, `asteroids-test`, `artillery-arch`, `artillery-test` |' "$ZN_ROOT/z-nile/README.md" &&
		grep -qF -- 'and `artillery/` (c0549) have the same home' "$ZN_ROOT/z-nile/README.md" &&
		grep -qF -- 'a game with its own home `artillery/` (c0549)' "$ZN_ROOT/z-nile/README.md" &&
		grep -qF -- 'c0549: `artillery`' "$ZN_ROOT/z-nile/skills/zz-rules/SKILL.md" || return 1
	# no document still says the home is to come
	! grep -nF -e 'its home comes in c0549' -e 'has no home yet' "$ZN_ROOT/AGENTS.md" "$ZN_ROOT/z-nile/README.md" \
		"$ZN_ROOT/z-nile/skills/zz-rules/SKILL.md"
}
check "AC6: AGENTS.md, both READMEs and zz-rules name artillery's home, and z-nile/README.md's skills table its skills" ac6

ac7() {
	# registration is the registry entry only: artillery is not retired, and the registry lists it
	! grep -qF -- "\"$N/.tracker\"" "$ZN_ROOT/z-nile/projects.toml" || { echo "the registry retires $N"; return 1; }
	grep -qxF -- "name = \"$N\"" "$ZN_ROOT/z-nile/projects.toml" || { echo "the registry lost $N"; return 1; }
	# no other home and no publishing changes: the other homes and the workflows are the merge base's, but for the
	# deploy paths-ignore entry of artillery's root (AC8)
	local base h
	base=$(git -C "$ZN_ROOT" merge-base HEAD origin/main) || return 1
	for h in pickman arcade portal snake invaders asteroids; do
		git -C "$ZN_ROOT" diff --quiet "$base" -- ":(top)$h/src" ":(top)$h/default.project.json" ":(top)$h/skills" ||
			{ echo "$h changed"; return 1; }
	done
	! git -C "$ZN_ROOT" diff "$base" -- ":(top).github" | grep -E '^[+-][^+-]' | grep -vF -- 'paths-ignore:' ||
		{ echo "a workflow changed beyond the paths-ignore entry"; return 1; }
}
check "AC7: artillery is registered and not retired, and no other home, place or workflow changes" ac7

check "AC8: artillery is registered: registry, tributaries, deploy paths-ignore, skills list and the docs" \
	lune run tests/run -- "$A/registry.spec.luau"

# the owner's approved design (this item's game-design.md, moved from c0548's, which c0549 absorbed), pinned by its
# SHA-256 so the claim does not read a file the branch can edit
ac9() {
	[[ $(shasum -a 256 <"$H/game-design.md") == "6a24add99f0fe523c1f700a9e499bf01e764e40ce8b3ad036ccb47f64476b822  -" ]]
}
check "AC9: artillery/game-design.md is the owner's approved design, byte for byte" ac9

finish
