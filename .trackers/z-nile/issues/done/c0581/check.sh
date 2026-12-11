#!/usr/bin/env bash
# Acceptance checks for c0581. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
# AC3 asks whether ac.sh itself overrides the suspension (it must not, the owner's round-2 Q3): nothing before it may
unset ZN_LUAU_SPECS
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0581 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0581"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: the suspension's pure rules (switch, partition, changed specs, skip record)" lune run tests/run -- "$A/suspend.spec.luau"
check "AC2: the runner skips unchanged z-nile suite specs only while origin/main suspends them, and runs the rest" lune run tests/run -- "$A/runner-suspended.spec.luau"
check "AC3: a ticket's check.sh does not override the suspension: ZN_LUAU_SPECS is unset after ac.sh" bash -c '[[ -z ${ZN_LUAU_SPECS+x} ]]'
check "AC4: watch-net's full and slow runs start with ZN_LUAU_SPECS=run" lune run tests/run -- "$A/watch-net-override.spec.luau"
check "AC5: the Go settings reader and setup carry [gate] luau_specs" lune run tests/run -- "$A/go-settings-gate.spec.luau"
check "AC6: the settings file reads cleanly, the gate's stages, the protected files, the guard list and the texts" lune run tests/run -- "$A/docs.spec.luau"
check "AC7: the committed z-nile/settings.toml is exactly the owner's switch" bash -c 'diff <(printf "[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\n") "$ZN_ROOT/z-nile/settings.toml"'
check "AC8: watch-net files one suite-red defect for a red its map already covers" lune run tests/run -- "$A/watch-net-red.spec.luau"

finish
