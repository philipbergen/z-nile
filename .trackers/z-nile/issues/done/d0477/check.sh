#!/usr/bin/env bash
# Acceptance checks for d0477. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0477 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0477"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
# AC1 runs under ac.sh's fence on purpose: the fence's inherited git hook setting is what the test must survive.
check "AC1: TestInitRunsNoGlobalHooks passes inside a check.sh, under ac.sh's fence" bash -c 'cd go && GOCACHE="$ZN_ROOT/.cache/go-build" go test -count=1 -run "^TestInitRunsNoGlobalHooks\$" ./internal/host/'

finish
