#!/usr/bin/env bash
# Acceptance checks for c0493. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0493 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0493"

# the published main AC5 compares against, printed outside `check` (a passing command's output is hidden)
echo "AC5 base: $(git -C "$ZN_ROOT" ls-remote --get-url origin) refs/heads/main"
check "AC1: cachepaths derives SHARED_BY_DESIGN runtime folders from ALLOWED plus file-anchored EXTERNAL_DIRS and rejects TOP_FILES and dynamic prefixes" \
	lune run tests/run -- "$A/cachepaths-shared.spec.luau"
check "AC2: spec-isolation passes on the real repository using derived SHARED_BY_DESIGN" \
	lune run tests/run -- tests/acceptance/c0049/spec-isolation.spec.luau
check "AC3: promote-check runs spec-isolation for z-nile and pickman issues, cleans up copies, and updates usage and banners" \
	lune run tests/run -- "$A/promote-isolation.spec.luau"
check "AC4: select and affected always include spec-isolation on non-sequestered spec changes, exclude sequestered specs, and zz-test restates all three rules" \
	lune run tests/run -- "$A/select-isolation.spec.luau"
check "AC5: the three overridden promoted acceptance specs equal their origin/main merge base plus exactly the reviewed c0493 hunks, byte for byte" \
	bash -c 'test "$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)" = c0a66d86d0631ab1df3813e90dcd4c8d50e8679170492830de490373665d7176 \
		|| { echo "narrow.py is not the reviewed file (its id-masked sha256 is pinned here, so the approval binds it)"; exit 1; }
		python3 -I "$1" "$2"' _ "$A/narrow.py" "$ZN_ROOT"
check "AC6: fast regression, doc-pin, and behavioral-requires specs stay green (slow.tsv specs verified via --slow)" \
	lune run tests/run -- \
		tests/acceptance/c0077/cache-paths.spec.luau \
		tests/acceptance/c0116/promote.spec.luau \
		tests/acceptance/c0116/docs.spec.luau \
		tests/acceptance/c0120/docs.spec.luau \
		tests/acceptance/c0165/select.spec.luau \
		tests/acceptance/c0239/docs.spec.luau \
		tests/acceptance/d0297/select.spec.luau \
		tests/acceptance/d0297/cli.spec.luau \
		tests/tooling/select-scope.spec.luau \
		tests/acceptance/c0460/requires.spec.luau

finish
