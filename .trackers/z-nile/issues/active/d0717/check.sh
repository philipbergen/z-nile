#!/usr/bin/env bash
# Acceptance checks for d0717. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0717 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0717"
FENCE="$PWD/lib/fence.sh"

blackbox() {
  local n=$1 file=$2 log
  log=$(mktemp "${TMPDIR:-/tmp}/d0717-ac$n.XXXXXX") || return 1
  if ! (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off D0717_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "^TestD0717AC${n}_" "$A/$file") >"$log" 2>&1; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  if ! grep -q -- "--- PASS: TestD0717AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac3() {
  (
    source "$FENCE" && cd "$PWD/go" && export GOTELEMETRY=off &&
      test -z "$(gofmt -l ./cmd/zn ./internal/cmd/query ./internal/cmd/work)" &&
      pickman_signal_jail -- go vet ./cmd/zn ./internal/cmd/query ./internal/cmd/work &&
      pickman_signal_jail -- go run ./cmd/sigguard &&
      pickman_signal_jail -- go test -count=1 ./cmd/zn ./internal/cmd/query ./internal/cmd/work ./internal/modtest
  )
}

check "AC1: zn live test-exec omits default ZN_LIVE_ROOT and ZN_LIVE_DIR while preserving explicit ZN_LIVE_DIR and other live ops' defaults" blackbox 1 ac1_test_exec_env_test.go
check "AC2: TestHotListFallsBackInCleanDivergedLinkedWorktree and TestCollectHotParityWithCollect pass with decoy ZN_LIVE_DIR and ZN_LIVE_ROOT set in the process environment" blackbox 2 ac2_hot_tests_test.go
check "AC3: touched Go packages pass gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest" ac3

finish
