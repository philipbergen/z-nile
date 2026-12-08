#!/usr/bin/env bash
# Acceptance checks for c0560. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0560 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0560"

check "AC1: AGENTS.md and zz-rules document the approval monitor rule, canonical command, and boundaries" \
  lune run tests/run -- "$A/docs.spec.luau"
check "AC2: Canonical poll command passes the PreToolUse hook for Claude bg, agy bg, and Claude Monitor" \
  lune run tests/run -- "$A/hook.spec.luau"
check "AC3: Canonical poll command runs through ./zn run in a fixture and exits 0 only once all pending issues pass" \
  lune run tests/run -- "$A/poll-fixture.spec.luau"
check "AC4: Existing promoted and tooling doc specs covering AGENTS.md and zz-rules stay green" \
  lune run tests/run -- \
    tests/acceptance/c0476/agents-md.spec.luau \
    tests/acceptance/c0457/boilerplate.spec.luau \
    tests/acceptance/c0191/docs.spec.luau \
    tests/acceptance/c0369/docs.spec.luau \
    tests/tooling/autonomy-matrix.spec.luau \
    tests/tooling/headless-autonomy.spec.luau \
    tests/tooling/ruling-wording.spec.luau \
    tests/meta/bound-every-probe.spec.luau

finish
