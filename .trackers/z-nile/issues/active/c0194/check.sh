#!/usr/bin/env bash
# Acceptance checks for c0194. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0194 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0194"

tmp_go_and_spec() {
	(
		cd go &&
			GOCACHE="$PWD/../.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off \
				go test -count=1 ./internal/tmp ./internal/proc
	) || return 1
	lune run tests/run -- "$A/tmp.spec.luau"
}
check "AC1: Go z-nile/go/internal/tmp and ./zn tmp make trees only under .cache/.tmp (refusing links), keep every ancestor .luaurc alias and Rokit tool out of them, sweep and report stale ones, jail unguarded-code runs and list the old ones" \
	tmp_go_and_spec
check "AC2: a plain mktemp in an agent session honours TMPDIR (z-nile/shim/mktemp), and the runner embeds the same text" \
	lune run tests/run -- "$A/shim.spec.luau"
# The live-jail case returns where the run is not jailed (Linux, an outer sandbox, a jailed clone: it must not turn the
# promoted gate red there); on macOS it must have run jailed, which it proves by a marker (as c0076's check does).
runner_cases() {
	rm -rf .cache/c0194-runner
	lune run tests/run -- "$A/runner.spec.luau" || return 1
	if [[ $(uname -s) == Darwin && ! -f .cache/c0194-runner/jailed-cases-ran ]]; then
		echo "the live-jail case did not run: run this check outside any other sandbox, so the specs are jailed"
		return 1
	fi
}
check "AC3: the runner's temp folder is a fresh pickman-run.* under .cache/.tmp, the jail closes the rest of it (on macOS the live-jail case ran), a temporary tree is not a fixture, an outer sandbox must close every .cache/.tmp, unowned run folders are cleared" runner_cases
check "AC4: par.sh, the gate, setup, remap and deploy-beta make no tree outside .cache/.tmp; the SessionStart hook and ./zn tmp work" \
	lune run tests/run -- "$A/callers.spec.luau"
check "AC5: AGENTS.md, SETUP.md and the skills name .cache/.tmp in the same words, Merging's clone is made, proved and removed by ./zn tmp, and unguarded-code runs go through ./zn tmp jail" \
	lune run tests/run -- "$A/docs.spec.luau"
ac6_regression() {
	../zn reach-check || return 1
	lune run tests/run -- tests/tooling/repo-fence.spec.luau tests/tooling/fence-leftovers.spec.luau tests/tooling/lock-start-ids.spec.luau \
		tests/tooling/migrate-odd.spec.luau tests/acceptance/c0060/fixture.spec.luau tests/acceptance/c0077/cache-paths.spec.luau \
		tests/acceptance/c0049/par-stages.spec.luau tests/acceptance/c0127/reuse.spec.luau tests/acceptance/c0172/merge.spec.luau \
		tests/acceptance/c0005/worktree.spec.luau tests/acceptance/c0052/new-spacing.spec.luau tests/acceptance/c0052/renumber.spec.luau \
		tests/tooling/remap-once.spec.luau tests/acceptance/c0120/runner-home.spec.luau tests/acceptance/c0114/layout.spec.luau tests/acceptance/c0077/replace-file.spec.luau \
		tests/acceptance/c0524/cutover-tree.spec.luau tests/acceptance/c0524/gate-and-hooks.spec.luau \
		tests/acceptance/c0610/cleanup-and-scratch.spec.luau tests/acceptance/f0616/runner-and-signal-jail.spec.luau \
		tests/acceptance/c0493/cachepaths-shared.spec.luau
}
check "AC6: the guards, cutover gate, testpool/scratch integrations and surrounding specs stay green" ac6_regression

finish