#!/usr/bin/env bash
# Acceptance checks for c0287. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/c0287 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0287"
FENCE="$PWD/lib/fence.sh"

accept() {
  local n=$1 log rc=0
  shift
  mkdir -p "$PWD/.cache" || return 1
  log=$(mktemp "$PWD/.cache/c0287-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0287_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -timeout 120s -v -run "^TestC0287AC${n}_" "$A/fakecli_dead_modes_test.go") >"$log" 2>&1 || rc=$?
  if [[ $rc -ne 0 ]] || ! grep -q -- "--- PASS: TestC0287AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    cat "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

hygiene() {
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "c0287's acceptance folder holds a .luau file: z-nile work is Go only" >&2
    return 1
  }
  [[ -z $(gofmt -l "$A") ]] || {
    echo "gofmt -l $A is not empty" >&2
    gofmt -l "$A" >&2
    return 1
  }
  stylua --check tests/lib/fakecli.luau || return 1
  selene tests/lib/fakecli.luau || return 1
}

check "AC1: the 7 dead modes (late, orphan, waitreview, slowreview, waitplain, silenttool, quietreview) are removed from fakecli.luau and have zero callers in z-nile/tests and z-nile/go" \
  accept 1
check "AC2: all 22 remaining modes in fakecli.luau are unique with zero duplicates, and the models preflight handler, FAKE_DELAY guard, ghdir log line, and stop/cap/push/tool mode bodies stay intact" \
  accept 2
check "AC3: acceptance folder is Go-only and gofmt-clean, and fakecli.luau passes stylua --check and selene" \
  hygiene

finish
