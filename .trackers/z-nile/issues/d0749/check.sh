#!/usr/bin/env bash
# Acceptance checks for d0749. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0749 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0749"
FENCE="$PWD/lib/fence.sh"

run_ac_test() {
  local want=$1 use_jail=$2 log rc=0 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/d0749-ac.XXXXXX") || return 1
  if ! (
    cd "$PWD/go" &&
      export GOTELEMETRY=off D0749_TOP="$ZN_ROOT" &&
      if [[ $use_jail == jail ]]; then
        source "$FENCE" &&
          pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "$want" "$A/signal_pool_test.go"
      else
        # AC2 spawns its own znlive serve --dir daemon; running it inside pickman_signal_jail would put parent and test-worker in the same sandbox.
        go test -count=1 -v -timeout 180s -run "$want" "$A/signal_pool_test.go"
      fi
  ) >"$log" 2>&1; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  if ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rc=1
  fi
  rm -f "$log"
  return $rc
}

ac3() {
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l ./internal/testpool "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      export GOTELEMETRY=off &&
      go vet ./internal/testpool &&
      go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 -timeout 180s ./internal/testpool ./internal/livecmd ./internal/modtest
  )
}

check "AC1: pickman_signal_jail routes go vet and go run (alongside go test and *.test) to pool-exec --kind signal when outer jail is nested or unavailable while refusing non-allowed commands and honoring ZN_TEST_POOL=off" run_ac_test '^TestD0749AC1_' jail
check "AC2: znlive pool-exec ValidateCommand accepts go vet and go run alongside go test and *.test for KindSignal while refusing general shell commands, unrelated go subcommands, and KindSpec go vet/run" run_ac_test '^TestD0749AC2_' direct
check "AC3: touched testpool Go packages pass gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/livecmd and internal/modtest" ac3

finish
