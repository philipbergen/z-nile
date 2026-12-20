#!/usr/bin/env bash
# Acceptance checks for d0722. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0722 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0722"
FENCE="$PWD/lib/fence.sh"

ac1() {
  local log
  log=$(mktemp "${TMPDIR:-/tmp}/d0722-ac1.XXXXXX") || return 1
  if ! (cd "$PWD/go" && GOTELEMETRY=off D0722_TOP="$ZN_ROOT" go test -count=1 -v -timeout 180s -run "^TestD0722AC1_" "$A/ac1_jailed_socket_test.go") >"$log" 2>&1; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  if ! grep -q -- "--- PASS: TestD0722AC1_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac2() {
  (
    source "$FENCE" && cd "$PWD/go" && export GOTELEMETRY=off &&
      test -z "$(gofmt -l ./internal/cmd/query ./internal/cmd/work)" &&
      pickman_signal_jail -- go vet ./internal/cmd/query ./internal/cmd/work &&
      pickman_signal_jail -- go run ./cmd/sigguard &&
      pickman_signal_jail -- go test -count=1 ./internal/cmd/query ./internal/cmd/work ./internal/modtest
  )
}

check "AC1: TestHotListFallsBackInCleanDivergedLinkedWorktree and TestCollectHotParityWithCollect pass with an 85-byte TMPDIR inside a macOS spec-style jail with ZN_LIVE_SOCKDIR set and unset and leave no leaked sockets" ac1
check "AC2: touched Go packages pass gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest" ac2

finish