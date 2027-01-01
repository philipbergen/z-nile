#!/usr/bin/env bash
# Acceptance checks for c0886. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/c0886 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0886"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

blackbox() {
  local n=$1 log rc unfmt cache
  unfmt=$(gofmt -l "$A/narrow_d0855_cap_spec_test.go") || return 1
  if [[ -n $unfmt ]]; then
    echo "FAIL: gofmt needed: $unfmt"
    return 1
  fi
  if [[ -n $(find "$A" -name '*.luau') ]]; then
    echo "FAIL: c0886 acceptance must hold no .luau files"
    return 1
  fi
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache" || return 1
  log=$(mktemp "$PWD/.cache/c0886-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOCACHE="$cache" GOTELEMETRY=off GOTOOLCHAIN=local C0886_TOP="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "^TestC0886AC${n}_" "$A/narrow_d0855_cap_spec_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestC0886AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: reopen_epoch_test.go narrows AC2, AC3, and AC4 cap-refusal refutes to non-fixed answers while leaving AC1 unchanged" blackbox 1
check "AC2: reopen_epoch_test.go is gofmt-clean and all four TestD0855AC1..AC4 acceptance tests pass" blackbox 2

finish
