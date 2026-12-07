#!/usr/bin/env bash
# Acceptance checks for c0283. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0283 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0283"

check "AC1: ./zn approve commits approval.md and the approved provenance row together, appends on redesign, and refuses dirty or bad provenance.md first" \
  lune run tests/run -- "$A/approve.spec.luau"
check "AC2: ./zn approve publishes approval.md and the matching approved row to origin/main in one commit, visible in ./zn who and ./zn board" \
  lune run tests/run -- "$A/approve.spec.luau"
check "AC3: approving an active issue on its raft's finished top layer keeps the layer finished and trace valid" \
  lune run tests/run -- "$A/active-layer.spec.luau"
check "AC4: the publish validator accepts an approved row only beside the matching approval.md row and keeps PUBLISHED unwidened" \
  lune run tests/run -- "$A/publish.spec.luau"
check "AC5: the narrowed c0369 specs stay pinned whole and zz-rules and README restate the approved row and publish rule" \
  lune run tests/run -- "$A/overrides.spec.luau" "$A/docs.spec.luau"
check "AC6: audit, lessons, pure unit tests, and the approve, provenance, board and who regression specs stay green" \
  bash -c '"$ZN_ROOT/zn" audit && "$ZN_ROOT/zn" lessons --check && lune run tests/run -- tests/tooling/provenance-approved.spec.luau tests/acceptance/c0263/provenance.spec.luau tests/acceptance/c0263/publish.spec.luau tests/acceptance/c0280/who.spec.luau tests/acceptance/c0284/board.spec.luau tests/acceptance/c0369/approve-branch.spec.luau tests/acceptance/c0369/approve-main.spec.luau tests/acceptance/c0369/approve-raft.spec.luau tests/acceptance/c0369/docs.spec.luau tests/tooling/approve.spec.luau tests/tooling/approve-publish.spec.luau'

finish
