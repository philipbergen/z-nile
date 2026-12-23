#!/usr/bin/env bash
# Acceptance checks for c0747. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0747 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0747"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 file=$2 want=$3 log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0747 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0747-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0747_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/$file") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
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
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/modtest ./internal/cmd/trace)
}

check "AC1: zn trace resolves CapturedText from the earliest commit with non-empty ## Problem after an empty tracker: new stub" gotest 1 captured_problem_test.go '^TestC0747AC1_'
check "AC2: zn trace preserves newest non-empty recapture, prefers post-stub fill over older capture, and skips empty stub variants" gotest 2 captured_problem_test.go '^TestC0747AC2_'
check "AC3: zn trace still fails closed with missing captured ## Problem when origin/main has only empty ## Problem commits" gotest 3 captured_problem_test.go '^TestC0747AC3_'
check "AC4: Go formatting, vet, sigguard, internal/modtest, and internal/cmd/trace tests pass" ac4

finish
