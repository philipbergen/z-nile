#!/usr/bin/env bash
# Acceptance checks for c0441. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0441 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0441"

# the published main AC7 compares against, printed outside `check` (a passing command's output is hidden)
echo "AC7 base: $(git -C "$ZN_ROOT" ls-remote --get-url origin) refs/heads/main"

check "AC1: main.luau is split into lazy cmd/<name>.luau modules and acyclic shared helpers with <= 100 ^local lines, top-only non-dispatch requires, and command parity" \
	lune run tests/run -- "$A/split-layout.spec.luau"

check "AC2: gate check fails when any file under z-nile/engine/ (recursively) has > 150 ^local lines, passes at 150, fails closed on empty/missing dir, runs in check.sh, and is allowed bare by guard-bash" \
	lune run tests/run -- "$A/local-limit.spec.luau"

check "AC3: zz-arch/main-luau-local-limit and zz-arch/engine-main-local-limit are retired, 200-local comments are removed under z-nile/engine/, and restated skill rules match" \
	lune run tests/run -- "$A/lessons-and-docs.spec.luau"

check "AC4: ZN_SPEC_TRACE records dispatched commands, usage, failing commands, and nested dirs, and fails closed with exit 2 on invalid paths" \
	lune run tests/run -- "$A/spec-trace.spec.luau"

check "AC5: tests/run --trace-out and z-nile/watch-trace record exercised commands and rewrite watch files accurately, failing closed on bad paths or failing specs" \
	lune run tests/run -- "$A/watch-trace.spec.luau"

check "AC6: real repository watch files pass watch-check and editing a single cmd/<name>.luau selects only specs exercising or reading it" \
	lune run tests/run -- "$A/real-watches.spec.luau"

check "AC7: the thirteen overridden promoted acceptance specs equal their origin/main merge base plus exactly the reviewed c0441 hunks, byte for byte" \
	bash -c 'test "$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)" = fbe58b1f0f6250cc6a2573516124b2a435af48885851b849c53e765948980fff \
		|| { echo "narrow.py is not the reviewed file (its id-masked sha256 is pinned here, so the approval binds it)"; exit 1; }
		python3 -I "$1" "$2"' _ "$A/narrow.py" "$ZN_ROOT"

# Note (zz-test/check-sh-never-runs-the-slow-tier): tests/acceptance/c0074/done-gate.spec.luau is in
# z-nile/tests/slow.tsv (15.4 s); it runs here because it is one of c0441's 13 overridden promoted
# specs, which neither --affected nor --full executes.
check "AC8: overridden promoted specs, updated tooling specs, structural meta specs, and CLI regression specs stay green" \
	lune run tests/run -- \
		tests/meta/architecture.spec.luau \
		tests/meta/scanning-loops.spec.luau \
		tests/acceptance/c0074/done-gate.spec.luau \
		tests/acceptance/c0077/cache-paths.spec.luau \
		tests/acceptance/c0081/publish-guard.spec.luau \
		tests/acceptance/c0115/docs.spec.luau \
		tests/acceptance/c0116/docs.spec.luau \
		tests/acceptance/c0118/metrics.spec.luau \
		tests/acceptance/c0120/docs.spec.luau \
		tests/acceptance/c0191/docs.spec.luau \
		tests/acceptance/c0239/done.spec.luau \
		tests/acceptance/c0239/land.spec.luau \
		tests/acceptance/c0278/docs.spec.luau \
		tests/acceptance/c0322/wiring.spec.luau \
		tests/acceptance/c0369/docs.spec.luau \
		tests/acceptance/c0455/docs.spec.luau \
		tests/acceptance/c0460/requires.spec.luau \
		tests/acceptance/c0466/wiring.spec.luau \
		tests/acceptance/c0493/promote-isolation.spec.luau \
		tests/acceptance/c0494/docs-preflight.spec.luau \
		tests/acceptance/f0464/docs.spec.luau \
		tests/acceptance/f0472/docs.spec.luau \
		tests/acceptance/f0475/doctor-cli.spec.luau \
		tests/tooling/bounded-review.spec.luau \
		tests/tooling/check-design-wiring.spec.luau \
		tests/tooling/gatequeue.spec.luau \
		tests/tooling/light-path.spec.luau \
		tests/tooling/light-publish.spec.luau \
		tests/tooling/models-activities.spec.luau \
		tests/tooling/rework-shipped.spec.luau \
		tests/tooling/tracker-guarded.spec.luau

finish
