#!/usr/bin/env bash
# Acceptance checks for c0468. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0468 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0468"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
# the published main AC1 and AC2 compare against, printed outside `check` (a passing command's output is hidden):
# a swapped origin is review's to catch
echo "AC1/AC2 base: $(git -C "$ZN_ROOT" ls-remote --get-url origin) refs/heads/main"
check "AC1: the seven promoted acceptance specs equal their merge base with origin's main plus exactly the reviewed c0468 narrowing hunks, byte for byte, and an already-narrowed or moved base is refused" \
	bash -c 'test "$(shasum -a 256 < "$1" | cut -d" " -f1)" = c1dd9024461a83f65a9b97fa260b8626f8dc23473d26d6879e95ccb72565a756 \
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
# c0302 design review 001 F6 (zz-test/check-sh-never-runs-the-slow-tier gives way to z-design/guards-name-slow-tier-specs):
# c0116/plan-cli.spec (16.2 s) and c0116/issue-design.spec (11.7 s) are in slow.tsv, so no --affected or --full gate runs
# them; running all seven narrowed specs once in parallel took ~78 s (f0399/land.spec 77.3 s) in prep E1.
check "AC3: all seven narrowed promoted acceptance specs pass (once, parallel, ~78 s)" \
	lune run tests/run -- \
		tests/acceptance/c0116/plan-cli.spec.luau \
		tests/acceptance/c0116/issue-design.spec.luau \
		tests/acceptance/c0116/docs.spec.luau \
		tests/acceptance/c0117/dispatch.spec.luau \
		tests/acceptance/f0399/pick.spec.luau \
		tests/acceptance/f0399/land.spec.luau \
		tests/acceptance/f0399/docs.spec.luau

finish
