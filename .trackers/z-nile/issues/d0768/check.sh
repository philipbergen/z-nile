#!/usr/bin/env bash
# Acceptance checks for d0768. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0768 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0768"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 file=$2 want=$3 name log rc unformatted
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "d0768 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/d0768-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off D0768_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/$file") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |\$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac4() {
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/modtest ./internal/cmd/done ./internal/cmd/spendutil)
}

check "AC1: ./zn done refuses a top layer conflicting with origin/main before running check.sh" gotest 1 d0768_test.go '^TestD0768AC1_DoneRefusesOriginMainConflictBeforeCheck$'
check "AC2: ./zn done on an --on base-raft stack conflicting with origin/main keeps the base-not-landed refusal" gotest 2 d0768_test.go '^TestD0768AC2_DoneOnBaseKeepsNotLandedRefusal$'
check "AC3: TestWriteBusSpendAndRowsForItemOffMain passes under a z-nile/bin/git wrapper shim with ZN_REAL_GIT set" gotest 3 d0768_test.go '^TestD0768AC3_BusTestIgnoresWrapperGitShim$'
check "AC4: Go formatting, vet, sigguard, and modtest/done/spendutil package tests pass" ac4

finish
