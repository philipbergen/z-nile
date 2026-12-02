#!/usr/bin/env bash
# Acceptance checks for c0469. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0469 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0469"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
# the published main AC1 and AC2 compare against, printed outside `check` (a passing command's output is hidden):
# a swapped origin is review's to catch
echo "AC1/AC2 base: $(git -C "$ZN_ROOT" ls-remote --get-url origin) refs/heads/main"
check "AC1: z-nile/tests/acceptance/c0458/walk.spec.luau equals its merge base with origin's main plus exactly the reviewed c0469 narrowing hunks in cases AC7 and AC9, byte for byte, and an already-narrowed or moved base is refused" \
	bash -c 'test "$(shasum -a 256 < "$1" | cut -d" " -f1)" = 252ca8dd3fb2dc5f45b3fc79822efcb0408f4ee6fcb0369329b3d91cb6554f1c \
		|| { echo "narrow.py is not the reviewed file (its sha256 is pinned here, so the approval binds it)"; exit 1; }
		python3 -I "$1" "$2"' _ "$A/narrow.py" "$ZN_ROOT"
check "AC2: no promoted acceptance spec is deleted and no engine or skill file is modified against the merge base with origin's main" \
	bash -c '
		set -e
		cd "$ZN_ROOT"
		tip=$(git ls-remote origin refs/heads/main | cut -f1)
		test -n "$tip"
		if ! git cat-file -e "${tip}^{commit}" 2>/dev/null; then
			echo "origin'\''s main ${tip:0:8} is not fetched: fetch origin main first"
			exit 1
		fi
		mb=$(git merge-base HEAD "$tip")
		deleted=$(git diff --diff-filter=D --name-only "$mb" -- z-nile/tests/acceptance)
		if [[ -n "$deleted" ]]; then
			echo "promoted acceptance spec(s) deleted:"
			echo "$deleted"
			exit 1
		fi
		touched=$(git diff --name-only "$mb" -- z-nile/engine z-nile/skills z-nile/README.md AGENTS.md \
			| grep -vE "^z-nile/skills/[^/]+/lessons/" || true)
		if [[ -n "$touched" ]]; then
			echo "engine or skill file(s) modified:"
			echo "$touched"
			exit 1
		fi
	'
check "AC3: z-nile/tests/acceptance/c0458/walk.spec.luau passes" \
	lune run tests/run -- tests/acceptance/c0458/walk.spec.luau

finish
