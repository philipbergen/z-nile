#!/usr/bin/env bash
# Acceptance checks for c0736. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0736 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0736"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local pat=$1 unformatted log rc
  unformatted=$(gofmt -l "$A") && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  [[ -z $(find "$A" -name '*.luau') ]] || {
    echo "c0736 acceptance must hold no .luau files"
    return 1
  }
  log=$(mktemp "${TMPDIR:-/tmp}/c0736-go.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off ZN_ROOT="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 240s -run "$pat" "$A/c0736_test.go") >"$log" 2>&1
  rc=$?
  local name="${pat#^}"
  name="${name%\$}"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name} \(" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: the three promoted specs match their exact narrowed hunks (rework --lessons plus the two c0522 drifts) with zero undeclared promoted-spec or runtime edits" \
  run_go_ac "^TestC0736AC1_NarrowedStubs$"
check "AC2: the three narrowed specs pass on today's tooling" \
  lune run tests/run -- \
  tests/acceptance/f0465/rework-guards.spec.luau \
  tests/acceptance/c0522/guess-and-rework.spec.luau \
  tests/acceptance/c0522/parity-cmds.spec.luau

finish
