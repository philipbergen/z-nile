#!/usr/bin/env bash
# Acceptance checks for d0771. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0771 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0771"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 file=$2 want=$3 name log rc unformatted
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "d0771 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/d0771-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off D0771_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 240s -run "$want" "$A/$file") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |\$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac2() {
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/modtest ./internal/cmd/spend ./internal/cmd/guardutil)
}

check "AC1: TestSpendSpanReadsSessionsAndSharesTokensOnce passes when TMPDIR contains dotted segments (.cache/tmp)" gotest 1 d0771_test.go '^TestD0771AC1_SpendTestPassesWithDottedTmpDir$'
check "AC2: Go formatting, vet, sigguard, and modtest/spend/guardutil package tests pass" ac2

finish
