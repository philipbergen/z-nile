#!/usr/bin/env bash
# Acceptance checks for d0752. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0752 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0752"
FENCE="$PWD/lib/fence.sh"

run_ac_test() {
  local name="$1"
  local log
  log=$(mktemp "${TMPDIR:-/tmp}/d0752-ac.XXXXXX") || return 1
  if ! (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off D0752_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "^${name}$" "$A/staged_land_dispatch_test.go") >"$log" 2>&1; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  if ! grep -q -- "--- PASS: ${name}" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac3() {
  (
    source "$FENCE" && cd "$PWD/go" && export GOTELEMETRY=off &&
      test -z "$(gofmt -l ./internal/cmd/land)" &&
      test -z "$(gofmt -l "$A/staged_land_dispatch_test.go")" &&
      pickman_signal_jail -- go vet ./internal/cmd/land &&
      pickman_signal_jail -- go run ./cmd/sigguard &&
      pickman_signal_jail -- go test -count=1 ./internal/cmd/land ./internal/modtest
  )
}

check "AC1: staged land under dispatch lands on origin/main, removes its stage, and skips PullMain without git merge or violations.jsonl" run_ac_test TestD0752AC1_StagedLandUnderDispatchSkipsPullMain
check "AC2: non-dispatched staged land still fast-forwards the main checkout via PullMain" run_ac_test TestD0752AC2_StagedLandNonDispatchedRunsPullMain
check "AC3: touched Go package z-nile/go/internal/cmd/land passes gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest" ac3

finish
