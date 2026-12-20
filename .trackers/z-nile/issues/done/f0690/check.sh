#!/usr/bin/env bash
# Acceptance checks for f0690. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0690 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0690"
FENCE="$PWD/lib/fence.sh"

# gotest <ac> <args...>: run matching TestF0690AC<ac>_ cases in the signal jail, requiring >=1 PASS and zero FAIL/SKIP.
gotest() {
  local n=$1 log rc
  shift
  log=$(mktemp "${TMPDIR:-/tmp}/f0690-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0690_GO_DIR="$PWD" pickman_signal_jail -- go test -count=1 -v -timeout 600s "$@") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestF0690AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac6() {
  gotest 6 -run "^TestF0690AC6_" "$A/distributed_test.go" || return 1
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 ./internal/cmd/approve ./internal/cmd/deliveryutil ./internal/modtest) || return 1
  ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0283/active-layer.spec.luau tests/acceptance/c0369/docs.spec.luau
}

check "AC1: modified-contract item approved directly on origin/<topLayer> via plumbing and non-forced push (append, unmodified, worktree precedence)" gotest 1 -run "^TestF0690AC1_" "$A/distributed_test.go"
check "AC2: emergent-only-on-layer item approved with shared approvable(), GuessedProblem, GuessesDroppedProblem, refuseAgent, and repeat idempotency" gotest 2 -run "^TestF0690AC2_" "$A/distributed_test.go"
check "AC3: non-fast-forward retry on unchanged hash, refuse on contract/raft/higher-layer change, idempotent on concurrent approval, fail after 3 tries" gotest 3 -run "^TestF0690AC3_" "$A/distributed_test.go"
check "AC4: fail loudly with no offline fallback or pending-approve ref on disabled/guarded/failed publish, deleted remote branch, or --publish" gotest 4 -run "^TestF0690AC4_" "$A/distributed_test.go"
check "AC5: walk discovery on synced and unsynced hosts, draft counting, and exclusion of stale/backlog/done/missing rafts" gotest 5 -run "^TestF0690AC5_" "$A/distributed_test.go"
check "AC6: approve/deliveryutil/modtest tests, gofmt, go vet, sigguard, c0283/c0369 specs, and no force-push flags" ac6

finish
