#!/usr/bin/env bash
# Acceptance checks for f0888. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/f0888 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0888"
FENCE="$PWD/lib/fence.sh"

WORK=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

copy() {
  [[ -n $WORK && -d $WORK/go ]] && return 0
  mkdir -p "$PWD/.cache" || return 1
  WORK=$(mktemp -d "$PWD/.cache/f0888-go.XXXXXX") || return 1
  cp -R "$PWD/go" "$WORK/go" || return 1
  cp "$A/ac1_singleflight_test.go" "$WORK/go/internal/proofcache/f0888_ac1_singleflight_test.go" || return 1
  cp "$A/ac2_takeover_test.go" "$WORK/go/internal/proofcache/f0888_ac2_takeover_test.go" || return 1
  cp "$A/ac3_safety_and_callers_test.go" "$WORK/go/internal/proofcache/f0888_ac3_safety_and_callers_test.go" || return 1
}

lint_acceptance() {
  local unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0888 acceptance must hold no .luau files"; return 1; }
}

run_ac() {
  local n=$1 log
  lint_acceptance || return 1
  copy || return 1
  log="$WORK/ac${n}.log"
  (source "$FENCE" && cd "$WORK/go" && GOTELEMETRY=off F0888_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "^TestF0888AC${n}_" ./internal/proofcache) >"$log" 2>&1 || {
    tail -n 80 "$log"
    return 1
  }
  grep -q -- "--- PASS: TestF0888AC${n}_" "$log" && ! grep -qE -- "--- (FAIL|SKIP): " "$log" || {
    tail -n 80 "$log"
    return 1
  }
}

ac4() {
  local unformatted hwork log rc
  lint_acceptance || return 1
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  go -C "$PWD/go" vet ./... || return 1
  go -C "$PWD/go" run ./cmd/sigguard . || return 1
  mkdir -p "$PWD/.cache" || return 1
  hwork=$(mktemp -d "$PWD/.cache/f0888-hygiene.XXXXXX") || return 1
  log="$hwork/hygiene.log"
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/modtest ./internal/proofcache ./internal/cmd/deliveryutil ./internal/cmd/check ./internal/cmd/proofcache) >"$log" 2>&1
  rc=$?
  if ((rc != 0)); then
    tail -n 80 "$log"
  fi
  rm -rf -- "${hwork:?}"
  return $rc
}

check "AC1: concurrent waiters block on atomic in-flight lease, reuse winner's passing receipt, recover on winner failure, and fast-path existing receipts" run_ac 1
check "AC2: waiters detect dead PID or mismatched kernel start id on sub-second poll, take over atomically with single winner, and fail closed on inconclusive probes" run_ac 2
check "AC3: lease enforces symlink safety, token-checked idempotent Release, cancel/timeout bounds, and deliveryutil/check caller wiring" run_ac 3
check "AC4: Go formatting, vet, sigguard, and affected Go package tests pass with zero .luau files in acceptance/" ac4

finish
