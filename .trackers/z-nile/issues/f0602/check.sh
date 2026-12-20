#!/usr/bin/env bash
# Acceptance checks for f0602. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0602 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0602"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_ac() {
  local name="$1" run_re="$2" cache t rc=0
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/f0602-${name}.XXXXXX") || return 1
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" \
        go test -count=1 -timeout 300s -v -run "$run_re" "$A/stack_test.go"
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

check "AC1: ready --on --optimistic chains same-tributary rafts without depends_on, records Stack: optimistic, and enforces fork/tributary/hold/f0399 guards" run_ac ac1 '^TestAC1_OptimisticTributaryStackingAndGuards$'
check "AC2: work next <tributary> --optimistic chains onto unique finished unheld tip and preserves non-optimistic decisions" run_ac ac2 '^TestAC2_WorkNextOptimisticContinuousFlow$'
check "AC3: approving an upper raft never lands unapproved/unmerged base rafts and done refuses unlanded or held rafts" run_ac ac3 '^TestAC3_OrderedMergeQueueNeverLandsUnapprovedBase$'
check "AC4: rework and stop hold transitive upper rafts in refs/zn/state/stack-hold and approve --queue surfaces them even without persisted ref" run_ac ac4 '^TestAC4_ReworkAndStopHoldUpperRaftsInInbox$'
check "AC5: refs/zn/state/stack-hold validates records strictly, syncs cleared holds via 3-way merge across clones, and leaves main untouched" run_ac ac5 '^TestAC5_StackHoldChannelValidationAndSync$'
check "AC6: restack --cascade rebuilds bases, restacks and re-checks upper rafts bottom-up, clears passing holds, and holds subtree on conflict or red check" run_ac ac6 '^TestAC6_CascadeRestackRecheckAndFailureHold$'
check "AC7: stack status lists chains/holds read-only and stack resolve enforces human terminal, ancestor health, and top-down drop" run_ac ac7 '^TestAC7_StackResolveHumanGuardAndDropTopDown$'

finish
