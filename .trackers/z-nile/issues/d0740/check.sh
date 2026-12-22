#!/usr/bin/env bash
# Acceptance checks for d0740. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0740 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0740"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 file=$2 want=$3 log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "d0740 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/d0740-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off D0740_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/$file") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac5() {
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/modtest ./internal/cmd/stateutil ./internal/cmd/sync ./internal/cmd/done ./internal/cmd/ready ./internal/cmd/stop ./internal/cmd/land ./internal/cmd/deliveryutil)
}

check "AC1: zn sync fast-forwards cleanly to origin/main and sweeps stale folders under multi-ref FETCH_HEAD and concurrent fetches" gotest 1 fetch_head_race_test.go '^TestD0740AC1_'
check "AC2: zn ready fast-forwards cleanly to origin/main under multi-ref FETCH_HEAD and concurrent fetches" gotest 2 fetch_head_race_test.go '^TestD0740AC2_'
check "AC3: concurrent zn sync calls serialize on .cache/main-sync.lock and symlinked lock fails closed" gotest 3 fetch_head_race_test.go '^TestD0740AC3_'
check "AC4: no production command runs bare git pull; PullMain, done.afterLanding, and sync.bring use locked explicit refspec merge" gotest 4 fetch_head_race_test.go '^TestD0740AC4_'
check "AC5: Go formatting, vet, sigguard, and affected command package tests pass" ac5

finish
