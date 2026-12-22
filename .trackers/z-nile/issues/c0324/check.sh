#!/usr/bin/env bash
# Acceptance checks for c0324. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0324 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0324"
FENCE="$PWD/lib/fence.sh"

blackbox() {
  local n=$1 file=$2 log
  mkdir -p "$PWD/.cache" || return 1
  log=$(mktemp "$PWD/.cache/c0324-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0324_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "^TestC0324AC${n}_" "$A/$file") >"$log" 2>&1
  local rc=$?
  if [[ $rc -ne 0 ]] || ! grep -q -- "--- PASS: TestC0324AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

hygiene() {
  (
    source "$FENCE" && cd "$PWD/go" && export GOTELEMETRY=off &&
      test -z "$(gofmt -l ./internal/cmd/idea ./internal/cmd/land)" &&
      pickman_signal_jail -- go vet ./internal/cmd/idea ./internal/cmd/land &&
      pickman_signal_jail -- go run ./cmd/sigguard &&
      pickman_signal_jail -- go test -count=1 ./internal/cmd/idea ./internal/cmd/land
  )
}

check "AC1: zn idea passes existing Decided, Scope decision, and carried-from lines to the author, preserves them verbatim in ## Problem (ignoring fenced blocks), and fails without writing files if any is missing from ## Problem even if present elsewhere or dropped in a revision" blackbox 1 ac1_preserve_test.go
check "AC2: worktree zn land accepts a challenged idea's files and records capture spend off main while refusing spend-only changes without an issue document" blackbox 2 ac2_land_test.go
check "AC3: touched Go packages pass gofmt, go vet, sigguard, and package tests" hygiene

finish
