#!/usr/bin/env bash
# Acceptance checks for c0766. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0766 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0766"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local pat="$1" log rc clean
  clean="${pat#^}"
  clean="${clean%$}"
  log=$(mktemp "${TMPDIR:-/tmp}/c0766.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off ZN_ROOT="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 600s -run "$pat" "$A/narrow_contract_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "--- PASS: ${clean} " "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac3_suites() {
  gotest '^TestC0766AC3_ProductionFiveSectionUntouched$' || return 1
  local unfmt
  unfmt=$(gofmt -l "$A/narrow_contract_test.go" go/internal/porttest/port_cases_test.go go/internal/porttest/port_golden_test.go \
    tests/acceptance/c0594/port_cases_test.go tests/acceptance/c0594/port_golden_test.go \
    tests/acceptance/d0487/restack_test.go tests/acceptance/d0759/restack_test.go \
    tests/acceptance/f0512/approve_autoland_test.go tests/acceptance/f0598/wait_test.go \
    tests/acceptance/f0618/ac3_approve_test.go tests/acceptance/f0690/distributed_test.go \
    tests/acceptance/f0709/batch_test.go)
  [[ -z $unfmt ]] || {
    echo "gofmt: $unfmt"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 600s \
    -run '^TestPortGolden/(approve|dispatch/chain-ready|dispatch/flushes-a-run-row|dispatch/other-review-modes|dispatch/rafting-gate|work/takes-a-ready-raft)' \
    ./internal/porttest) || return 1
  ZN_LUAU_SPECS=run lune run tests/run -- \
    tests/acceptance/c0283/approve.spec.luau \
    tests/acceptance/c0283/active-layer.spec.luau \
    tests/acceptance/c0523/commit-finish-restack-salvage-done.spec.luau \
    tests/acceptance/c0523/parity-cmds.spec.luau \
    tests/acceptance/c0546/cli-parity.spec.luau \
    tests/acceptance/c0546/guesses-and-rounds.spec.luau \
    tests/acceptance/f0465/approve-apply-rework.spec.luau \
    tests/acceptance/f0465/pre-code-ready.spec.luau \
    tests/acceptance/f0465/pre-code-work.spec.luau \
    tests/acceptance/f0465/rework-code.spec.luau \
    tests/acceptance/f0465/rework-design-idea.spec.luau \
    tests/acceptance/f0465/rework-guards.spec.luau \
    tests/acceptance/c0369/docs.spec.luau \
    tests/acceptance/c0716/narrowed.spec.luau
}

check "AC1: all 19 hash-building promoted test files and port_cases_test twin derive contract headings dynamically via trackerfmt or sealcore with zero hardcoded 5-section lists or c0546 digests" \
  gotest '^TestC0766AC1_DynamicContractHashing$'
check "AC2: all 6 invalidation tests mutate ## Solution instead of ## Design or ## Test plan, c0283/approve keeps contract.hash(, and all 8+8 c0594/porttest goldens mask contract digests with byte-identical port_golden_test and port_cases_test twins" \
  gotest '^TestC0766AC2_SolutionEditsAndGoldenMasks$'
check "AC3: production 5-section hashing stays untouched and all affected Go/Luau suites plus c0369 and c0716 checks pass on current main" \
  ac3_suites
check "AC4: simulating f0704's 3-section contractHeads cutover in a throwaway copy passes approval goldens and f0618 stale-pending-ref" \
  gotest '^TestC0766AC4_ThreeSectionCutoverSimulation$'

finish
