#!/usr/bin/env bash
# Acceptance checks for d0498. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0498 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0498"
FENCE="$PWD/lib/fence.sh"

ac1() {
  local work log rc=0
  mkdir -p "$PWD/.cache" || return 1
  work=$(mktemp -d "$PWD/.cache/d0498-ac1.XXXXXX") || return 1
  log="$work/ac1.log"
  if ! (
    source "$FENCE" &&
      cd "$PWD/go" &&
      export GOTELEMETRY=off D0498_TOP="$ZN_ROOT" &&
      pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "^TestD0498AC1_" "$A/ac1_salvage_layer_one_test.go"
  ) >"$log" 2>&1; then
    tail -n 80 "$log"
    rm -rf -- "${work:?}"
    return 1
  fi
  if ! grep -q -- "--- PASS: TestD0498AC1_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rc=1
  fi
  rm -rf -- "${work:?}"
  return $rc
}

ac2() {
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      export GOTELEMETRY=off &&
      test -z "$(gofmt -l ./internal/cmd/salvage "$A")" &&
      pickman_signal_jail -- go vet ./internal/cmd/salvage &&
      pickman_signal_jail -- go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 ./internal/cmd/salvage ./internal/modtest
  )
}

check "AC1: salvage classifies a finished layer 1 behind origin/main as finished, salvages layer 2 onto it, and treats rerun as already finished" ac1
check "AC2: salvage Go hygiene passes (gofmt, go vet, sigguard, and internal/cmd/salvage + internal/modtest tests)" ac2

finish
