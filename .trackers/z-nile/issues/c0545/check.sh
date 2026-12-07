#!/usr/bin/env bash
# Acceptance checks for c0545. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0545 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0545"
# c0441's watch-trace spec, which this item overrides: promoted under tests/acceptance/c0441 once c0441 is done
# (depends_on), else still in its item's folder (then AC4 fails closed: the base is not the one reviewed)
W="$PWD/tests/acceptance/c0441"
[[ -d $W ]] || W="$ZN_ROOT/$(cd "$ZN_ROOT" && ./zn find c0441)/acceptance"

# the published main AC4 compares against, printed outside `check` (a passing command's output is hidden)
echo "AC4 base: $(git -C "$ZN_ROOT" ls-remote --get-url origin) refs/heads/main"

check "AC1: gate-queue files, ./zn gate-queue, runtime callers, and exit-75 handling in ac.sh and the watch net are removed" \
	lune run tests/run -- "$A/removal.spec.luau" "$A/watchnet.spec.luau"

check "AC2: concurrent outermost tests/run invocations overlap, check.sh runs the bounded gate directly after kzone.sh, and the kzone guard stays" \
	lune run tests/run -- "$A/concurrency.spec.luau" tests/tooling/kzone.spec.luau

check "AC3: the zz-test d0426 paragraph and the kernel-memory lesson describe no part of the queue, keep kzone.sh, its levels and one gate at a time, and the lessons still parse" \
	bash -c 'lune run tests/run -- "$1" && (cd "$2" && ./zn lessons --check)' _ "$A/docs.spec.luau" "$ZN_ROOT"

check "AC4: the three overridden promoted acceptance specs equal their origin/main merge base plus exactly the reviewed c0545 hunks, byte for byte" \
	bash -c 'test "$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)" = 3334d0e92c50d1fc2dfc2bbb7fcebff9b1e170b5de0307aa11485226fb0ca051 \
		|| { echo "narrow.py is not the reviewed file (its id-masked sha256 is pinned here, so the approval binds it)"; exit 1; }
		python3 -I "$1" "$2"' _ "$A/narrow.py" "$ZN_ROOT"

check "AC5: overridden promoted specs and updated regression/guard specs stay green" \
	lune run tests/run -- \
		tests/acceptance/c0466/preflight.spec.luau \
		tests/acceptance/c0120/check-paths.spec.luau \
		tests/acceptance/c0371/check-paths-homes.spec.luau \
		"$W/watch-trace.spec.luau" \
		tests/tooling/kzone.spec.luau \
		tests/tooling/autospend-cli.spec.luau \
		tests/tooling/restack-guard.spec.luau \
		tests/tooling/repo-fence.spec.luau \
		tests/meta/scanning-loops.spec.luau \
		tests/acceptance/c0193/tree.spec.luau \
		tests/acceptance/c0077/cache-paths.spec.luau \
		tests/acceptance/c0466/wiring.spec.luau

finish
