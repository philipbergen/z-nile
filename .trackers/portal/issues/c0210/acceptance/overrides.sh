#!/usr/bin/env bash
# c0210 AC12: each test file this issue overrides is the file as the branch's merge base with main had it plus the reviewed
# hunks (overrides.patch) and nothing else, so main's later work on the same files is the merge's to judge, not this check's;
# and no other test file changes. Pattern: c0121's overrides.sh (zz-test, "Pin narrowed promoted specs whole").
# SEQUESTERED; a check.sh-only script (no .spec name): it runs only while sequestered. Usage: overrides.sh [<main tip>]
# (default: the tip of origin's main, read from origin itself; unreadable or not local = red).
set -euo pipefail
export GIT_NO_REPLACE_OBJECTS=1
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
# promoted (`./zn done` judged the branch with the sequestered copy, then moved this folder to portal/tests/acceptance/c0210):
# the merge it judged is on main, so there is no delta left to judge, and a later item's run of c0210's check.sh is not red
# for it (design review 002 F4). check.sh runs this copy only when the sequestered folder is gone.
if [[ $HERE == */tests/acceptance/c0210 ]]; then
	echo "AC12: c0210 is done; its overrides were judged at its merge"
	exit 0
fi
TOP="$(git -C "$HERE" rev-parse --show-toplevel)"
TIP="${1:-$(git -C "$TOP" ls-remote origin refs/heads/main | cut -f1)}"
[[ -n $TIP ]] || { echo "AC12: the tip of origin's main is unreadable" >&2; exit 1; }
git -C "$TOP" cat-file -e "$TIP^{commit}" || { echo "AC12: main's tip $TIP is not in this repository: fetch origin" >&2; exit 1; }
if git -C "$TOP" merge-base --is-ancestor HEAD "$TIP"; then
	echo "AC12: HEAD is already part of main $TIP: there is no branch delta to judge (an unimplemented tree must not pass)" >&2
	exit 1
fi
BASE="$(git -C "$TOP" merge-base HEAD "$TIP")" || { echo "AC12: HEAD and main $TIP share no history" >&2; exit 1; }
PATCH="$HERE/overrides.patch"
[[ -s $PATCH ]] || { echo "AC12: overrides.patch is missing or empty" >&2; exit 1; }
# the files the patch changes, in its order; each must exist at the merge base (f0169's and c0194's promoted copies exist
# once those items are done, which c0210's depends_on asks before it is readied)
FILES=(
	pickman/tests/acceptance/c0003/runner-e2e.spec.luau
	pickman/tests/acceptance/c0003/runner.spec.luau
	pickman/tests/acceptance/c0015/deploy-cli.spec.luau
	pickman/tests/acceptance/c0015/deploy-e2e.spec.luau
	pickman/tests/acceptance/c0015/workflow.spec.luau
	pickman/tests/acceptance/c0064/deploy.spec.luau
	pickman/tests/acceptance/c0064/docs.spec.luau
	pickman/tests/acceptance/c0064/plan.spec.luau
	pickman/tests/acceptance/c0064/runtime.spec.luau
	pickman/tests/acceptance/c0064/workflow.spec.luau
	z-nile/tests/acceptance/c0120/ci.spec.luau
	z-nile/tests/acceptance/c0120/docs.spec.luau
	z-nile/tests/acceptance/c0120/layout.spec.luau
	z-nile/tests/acceptance/c0172/cicd.spec.luau
	z-nile/tests/acceptance/c0172/merge.spec.luau
	z-nile/tests/acceptance/c0172/narrowed.spec.luau
	z-nile/tests/acceptance/c0557/game-decouple.spec.luau
	z-nile/tests/inputs.tsv
	z-nile/tests/lib/loops.luau
	pickman/tests/acceptance/f0169/live.spec.luau
	pickman/tests/acceptance/f0169/workflow.spec.luau
	z-nile/tests/acceptance/c0194/callers.spec.luau
)
# f0169's sequestered live.spec requires `@scripts/lib/...`; its promoted copy may name `@pickman_scripts/lib/...` (c0557's
# alias for pickman's deploy scripts): the patch is written against the second, so the first is normalised before it applies
ALIASED=pickman/tests/acceptance/f0169/live.spec.luau
mkdir -p "$TOP/portal/.cache"
TMP="$(mktemp -d "$TOP/portal/.cache/c0210-ac12.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT
# a repository of its own, so git apply works from its top and never reaches the real one
git -C "$TMP" init -q
for f in "${FILES[@]}"; do
	mkdir -p "$TMP/$(dirname "$f")"
	git -C "$TOP" show "$BASE:$f" >"$TMP/$f" 2>/dev/null || {
		echo "AC12: $f is not at the merge base $BASE (is its item done?)" >&2
		exit 1
	}
done
sed -i.orig 's#require("@scripts/lib/#require("@pickman_scripts/lib/#g' "$TMP/$ALIASED" && rm -f "$TMP/$ALIASED.orig"
git -C "$TMP" apply "$PATCH" || { echo "AC12: the reviewed hunks no longer apply to the merge base $BASE with main $TIP" >&2; exit 1; }
bad=0
for f in "${FILES[@]}"; do
	cmp -s "$TMP/$f" "$TOP/$f" || { echo "AC12: differs from the merge base plus the reviewed hunks: $f" >&2; bad=1; }
done
# and it changes no other test file: its changes since the merge base, in the working tree, under every project's tests/
# list only the files above, each modified in place with its mode unchanged; watch files (which `./zn finish` rewrites)
# modified or added; and, new, only the Games place's runtime scripts (portal/tests/runtime/games/). No rename shows as
# only its destination (--no-renames), nothing else is new or untracked (c0210's promoted folder does not exist until
# `done`), and a git failure is red. The reads go into variables, so a failing git is not an empty list.
is_watch() { [[ $1 == */watch.txt || $1 == *.watch.txt ]]; }
is_own_new() { [[ $1 == portal/tests/runtime/games/*.luau ]]; }
RAW="$(git -C "$TOP" diff --no-renames --raw "$BASE" -- ':(glob)*/tests/**')" || { echo "AC12: git diff against the merge base failed" >&2; exit 1; }
NEW="$(git -C "$TOP" ls-files -o --exclude-standard -- ':(glob)*/tests/**')" || { echo "AC12: git ls-files failed" >&2; exit 1; }
FLAGS="$(git -C "$TOP" ls-files -v -- ':(glob)*/tests/**')" || { echo "AC12: git ls-files -v failed" >&2; exit 1; }
HIDDEN="$(grep -E '^[a-zS] ' <<<"$FLAGS" || true)"
if [[ -n $HIDDEN ]]; then
	echo "AC12: test files hidden from git's working-tree view (assume-unchanged or skip-worktree): $HIDDEN" >&2
	bad=1
fi
while IFS= read -r f; do
	[[ -n $f ]] || continue
	is_own_new "$f" && continue
	echo "AC12: untracked file under tests/ that c0210 does not own: $f" >&2
	bad=1
done <<<"$NEW"
while IFS=$'\t' read -r meta f; do
	[[ -n $meta ]] || continue
	owned=0
	for o in "${FILES[@]}"; do [[ $f == "$o" ]] && owned=1; done
	read -r om nm _ _ st <<<"${meta#:}"
	if [[ $owned == 1 && $st == M && $om == "$nm" ]]; then continue; fi
	if is_watch "$f" && [[ ($st == M && $om == "$nm") || ($st == A && $nm == 100644) ]]; then continue; fi
	if is_own_new "$f" && [[ $st == A && $nm == 100644 ]]; then continue; fi
	echo "AC12: changes a test file it does not own, or not in place ($st $om $nm): $f" >&2
	bad=1
done <<<"$RAW"
exit $bad
