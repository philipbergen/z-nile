#!/usr/bin/env bash
# Acceptance checks for c0314. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0314 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0314"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 file=$2 want=$3 log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0314 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0314-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/$file") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac3() {
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/trackerfmt ./internal/cmd/query ./internal/cmd/stateutil ./internal/cmd/deliveryutil ./internal/cmd/approve ./internal/cmd/status ./internal/cmd/stagegate ./internal/completion ./internal/modtest)
}

check "AC1: ./zn approve applies the same open-list rule as ./zn ready across worktree, origin/main, origin/<layer>, and batch paths" gotest 1 openlist_test.go '^TestC0314AC1_'
check "AC2: refute lines carrying a severity tag are parsed across rounds, status prepared, and approve while preserving review severity checks" gotest 2 openlist_test.go '^TestC0314AC2_'
check "AC3: Go formatting, vet, sigguard, modtest, and touched-package tests pass" ac3

finish
