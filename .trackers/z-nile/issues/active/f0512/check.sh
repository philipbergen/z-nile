#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"

A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0512"

check "AC1: optimistic staging, rollback, trace green, idempotent retry, restack, and in-process merge-on-approve" lune run tests/run -- "$A/optimistic-done.spec.luau"
check "AC2: stageproof pure parser, non-approval tree hash, fail-closed matcher, and trace staged.md allowance" lune run tests/run -- tests/tooling/stageproof.spec.luau
check "AC3: approveland land-readiness rules and work.forRaft/work.decide stage and dispatched-wait transitions" lune run tests/run -- tests/tooling/approveland.spec.luau
# Slow-tier regression guard (~19s; skipped by --affected/--full because listed in z-nile/tests/slow.tsv)
check "AC4: slow-tier c0369/approve-raft regression guard stays green" lune run tests/run -- tests/acceptance/c0369/approve-raft.spec.luau

finish
