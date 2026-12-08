#!/usr/bin/env bash
# c0549 E1: scaffold artillery/ in the checkout named by $1 (default: this checkout's top) by copying asteroids/'s
# home files and renaming, then the three files written for artillery (architecture.md and the two skills, beside
# this script in home/). It copies no feature of asteroids (its Logic, its game-design.md) and writes no watch file:
# `./zn finish` writes those for the layer's new specs. Run it in a prototype clone, or once by the executor.
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
TOP="${1:-$(git -C "$HERE" rev-parse --show-toplevel)}"
cd "$TOP"
[[ -f artillery/game-design.md ]] || { echo "E1: artillery/game-design.md is missing: do Implementation step 1 (registration) first" >&2; exit 1; }
[[ ! -e artillery/check.sh ]] || { echo "E1: artillery/ already has a home" >&2; exit 1; }

# the home's plain files, renamed (no asteroids word is left in any of them)
for f in .luaurc check.sh default.project.json selene.toml stylua.toml \
	src/client/Main.client.luau src/server/Main.server.luau src/shared/Logic/.gitkeep \
	tests/run.luau tests/inputs.tsv tests/lib/t.luau tests/lib/renamed.luau tests/lib/place.luau \
	tests/meta/architecture.spec.luau tests/meta/fence.spec.luau tests/meta/home.spec.luau \
	tests/place/library.spec.luau; do
	mkdir -p "artillery/$(dirname "$f")"
	sed -e 's/c0184 scaffold/c0549 scaffold, as c0184/' -e 's/asteroids/artillery/g' -e 's/Asteroids/Artillery/g' \
		"asteroids/$f" >"artillery/$f"
done
chmod +x artillery/check.sh
# the tracker root's .luaurc (the home rule checks it resolves to the home's aliases: sequestered specs run with it)
# and the empty active folders every sibling root keeps
sed 's/asteroids/artillery/g' .trackers/asteroids/.luaurc >.trackers/artillery/.luaurc
mkdir -p .trackers/artillery/issues/active .trackers/artillery/rafts/active
: >.trackers/artillery/issues/active/.gitkeep
: >.trackers/artillery/rafts/active/.gitkeep
cp "$HERE/home/architecture.md" artillery/architecture.md
mkdir -p artillery/skills/artillery-arch artillery/skills/artillery-test
cp "$HERE/home/skills/artillery-arch/SKILL.md" artillery/skills/artillery-arch/SKILL.md
cp "$HERE/home/skills/artillery-test/SKILL.md" artillery/skills/artillery-test/SKILL.md
if grep -rn -i asteroids artillery .trackers/artillery/.luaurc --exclude=game-design.md; then
	echo "E1: a copied file still names asteroids" >&2
	exit 1
fi
echo "E1: artillery/ scaffolded; next: ./zn skills (links .claude/skills/artillery-*)"
