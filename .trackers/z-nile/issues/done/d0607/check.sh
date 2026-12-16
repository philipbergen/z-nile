#!/usr/bin/env bash
# Acceptance checks for d0607. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0607 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0607"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: with none and with all of the session's git config variables set, every Init control step runs and passes" \
  lune run tests/run -- "$A/controls-run.spec.luau"
check "AC2: a control step's git reads only the fixture's .gitconfig with none, each alone and all of the variables set" \
  lune run tests/run -- "$A/control-env-each.spec.luau"

finish
