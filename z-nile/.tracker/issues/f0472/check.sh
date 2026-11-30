#!/usr/bin/env bash
# Acceptance checks for f0472. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0472 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0472"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: pure salvageplan parses raise-stop commits, excludes raised and direct/transitive dependents, orders layers, filters old-raft/sequestered paths, and detects empty-start layers" lune run tests/run -- "$A/plan.spec.luau"
check "AC2: ./zn salvage end to end cherry-picks eligible unraised layers into finished layers of a new raft, drops old-raft and post-finish files, opens draft PRs, passes stack and audit, and is idempotent" lune run tests/run -- "$A/happy.spec.luau"
check "AC3: ./zn salvage excludes direct and transitive dependents of raised tickets, supports partial salvage and resume, accepts empty started layers, and refuses layers with worker commits" lune run tests/run -- "$A/rules.spec.luau"
check "AC4: ./zn salvage refuses main checkout, plain-stopped, active-source, backlog-target and self-salvage, and rolls back a conflicting or red-check layer cleanly while keeping earlier passing layers" lune run tests/run -- "$A/guards.spec.luau"
check "AC5: main.luau USAGE/READ_ONLY/main-checkout guard and zz-rules, z-stop, zz-execute skills document ./zn salvage" lune run tests/run -- "$A/docs.spec.luau"

finish
