#!/usr/bin/env bash
# Acceptance checks for c0502. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0502 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0502"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
# the published main AC1 and AC2 compare against, printed outside `check` (a passing command's output is hidden)
echo "AC1/AC2 base: $(git -C "$ZN_ROOT" ls-remote --get-url origin) refs/heads/main"
check "AC1: the four narrowed promoted acceptance specs equal their merge base with origin's main plus exactly the reviewed c0502 hunks, byte for byte, and a partial or drifted base is refused" \
	bash -c 'test "$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)" = 040b2376a537d139e5606605c894c054ed234ff70cd7ff7337f8a35e9f010c22 \
		|| { echo "narrow.py is not the reviewed file (its id-masked sha256 is pinned here, so the approval binds it)"; exit 1; }
		python3 -I "$1" "$2"' _ "$A/narrow.py" "$ZN_ROOT"
check "AC2: no promoted acceptance spec is deleted and no engine, Go wrapper, skill (outside lessons/), README, AGENTS.md, or unrelated promoted spec is modified against the merge base with origin's main" \
	bash -c 'test "$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)" = 040b2376a537d139e5606605c894c054ed234ff70cd7ff7337f8a35e9f010c22 \
		|| { echo "narrow.py is not the reviewed file (its id-masked sha256 is pinned here, so the approval binds it)"; exit 1; }
		python3 -I "$1" "$2" --scope' _ "$A/narrow.py" "$ZN_ROOT"
check "AC3: all four narrowed promoted acceptance specs, spec-isolation, and z-nile architecture meta spec pass on the current codebase" \
	lune run tests/run -- \
		tests/acceptance/f0399/docs.spec.luau \
		tests/acceptance/f0399/land.spec.luau \
		tests/acceptance/f0464/single.spec.luau \
		tests/acceptance/f0472/guards.spec.luau \
		tests/acceptance/c0049/spec-isolation.spec.luau \
		tests/meta/architecture.spec.luau

finish
