#!/usr/bin/env bash
# Acceptance checks for f0617. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0617 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0617"

check "AC1: internal/statebus refs/zn/state/* channels, CAS, supersession, merge, and validation" lune run tests/run -- "$A/statebus.spec.luau"
check "AC2: internal/trackerindex hot tree-SHA index, loose/packed refs, zero-git warm hits, and incremental rebuild" lune run tests/run -- "$A/trackerindex.spec.luau"
check "AC3: znlive hot index RPCs and web endpoints under 5 ms with async refs/zn/state/* sync off main" lune run tests/run -- "$A/hot-znlive.spec.luau"
check "AC4: zn status/fold/recombine/release/new raft on refs/zn/state/status and hot CLI queries with fallback" lune run tests/run -- "$A/cli-status-claims.spec.luau"
check "AC5: zn spend/record/dispatch on refs/zn/state/spend, metrics/who union, and fail-closed broker validation" lune run tests/run -- "$A/cli-spend-broker.spec.luau"
check "AC6: human-readable designs/specs/approvals/done binds stay on main and daemon guards hold" lune run tests/run -- "$A/non-goals-and-guards.spec.luau"
ac7_hygiene_and_porttest() {
  lune run tests/run -- "$A/go-hygiene-and-docs.spec.luau" || return 1
  local g
  for g in \
    golden-dispatch__chain-design.txt \
    golden-dispatch__conflict.txt \
    golden-dispatch__design-step.txt \
    golden-dispatch__gate-refuses.txt \
    golden-dispatch__head-moved.txt \
    golden-land__behind.txt \
    golden-land__capture.txt \
    golden-land__message.txt \
    golden-work__nothing-ready.txt; do
    cmp "$ZN_ROOT/z-nile/go/internal/porttest/testdata/port/${g}" \
      "$ZN_ROOT/z-nile/tests/acceptance/c0594/${g}" || {
      echo "c0594 twin golden mismatch: ${g}"
      return 1
    }
  done
  (cd "$ZN_ROOT/z-nile/go" && go test -count=1 ./internal/porttest)
}

check "AC7: Go hygiene, stdlib-only, doc comments, sigguard, live watch coverage, porttest twins, and skill docs" ac7_hygiene_and_porttest

finish
