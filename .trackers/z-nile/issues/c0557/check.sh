#!/usr/bin/env bash
# Acceptance checks for c0557. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0557 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0557"

check "AC1: all seven game/library suites reach zero Engine Luau, pickman_scripts and pickman/scripts are decoupled, and reach-check passes" lune run tests/run -- "$A/game-decouple.spec.luau"
check "AC2: new pure Luau test-runner modules in z-nile/tests/lib pass strictness, boundary parity, loop, and scanner checks" lune run tests/run -- "$A/testlib-modules.spec.luau"
check "AC3: all shared z-nile/tests/lib helpers and 11 permanent Luau guard/runner specs are decoupled and preserve runtime behavior" lune run tests/run -- "$A/helpers-decoupled.spec.luau" tests/acceptance/c0049/spec-isolation.spec.luau tests/tooling/affected.spec.luau tests/tooling/game-roots.spec.luau tests/tooling/repo-fence.spec.luau
check "AC4: z-nile/tests/meta specs are decoupled from Engine Luau, preserve checks, stay excluded from go-parity, and pass" lune run tests/run -- "$A/meta-decoupled.spec.luau" tests/meta/architecture.spec.luau tests/meta/bound-every-probe.spec.luau tests/meta/scanning-loops.spec.luau
check "AC5: all 33 overridden promoted acceptance specs and 6 rewired tooling/game specs preserve cases and assertions under whole-file pin verification" lune run tests/run -- "$A/overrides-pinned.spec.luau"
check "AC6: go-migration.md records Q3C and c0524 rework contract, watch-check passes, and legacy Luau modules stay intact pre-cutover" lune run tests/run -- "$A/docs-and-non-goals.spec.luau"

finish
