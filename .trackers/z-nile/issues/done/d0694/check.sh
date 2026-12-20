#!/usr/bin/env bash
# Acceptance checks for d0694. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0694 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0694"

check "AC1: multi-spec and single-spec misses file one watch-map-miss gate chore with non-vacuous check.sh" lune run tests/run -- "$A/watch-map-miss.spec.luau"
check "AC2: watch-map-miss deduplicates against open chores only without suppressing fresh misses or triggering suite-red" lune run tests/run -- "$A/watch-map-miss-dedupe.spec.luau"
check "AC3: pruning-only and slow-tier failures keep filing defects without watch-map-miss" lune run tests/run -- "$A/watch-map-miss-regression.spec.luau"
check "AC4: watchcmd Go tests pass" go -C go test -count=1 ./internal/cmd/watchcmd
check "AC5: watch-map tooling spec passes" env ZN_LUAU_SPECS=run lune run tests/run -- tests/tooling/watch-map.spec.luau

finish
