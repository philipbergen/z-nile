#!/usr/bin/env bash
# Acceptance checks for d0855. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/d0855 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0855"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

blackbox() {
  local n=$1 log rc unfmt cache
  unfmt=$(gofmt -l "$A/reopen_epoch_test.go") || return 1
  if [[ -n $unfmt ]]; then
    echo "FAIL: gofmt needed: $unfmt"
    return 1
  fi
  if [[ -n $(find "$A" -name '*.luau') ]]; then
    echo "FAIL: d0855 acceptance must hold no .luau files"
    return 1
  fi
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache" || return 1
  log=$(mktemp "$PWD/.cache/d0855-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOCACHE="$cache" GOTELEMETRY=off GOTOOLCHAIN=local D0855_TOP="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "^TestD0855AC${n}_" "$A/reopen_epoch_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestD0855AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: scope-decision reopen (design: ready -> design: draft without rework.md) rebases to round 4 of 6, runs design-review-004.md as epoch round 1, and preserves legacy reviews" blackbox 1
check "AC2: un-reopened risky issue with 3 design reviews and design: draft stays settled at round 3 of 3 and dispatch refuses round 4 without invoking CLI" blackbox 2
check "AC3: reopen epoch stays pinned to the reopen commit (caps at round 6 of 6) and a second ready -> draft reopen rebases to round 7 of 9" blackbox 3
check "AC4: rework.md design-stage reopen shares the same pinned epoch (starts at 4 of 6 and stops at 6 of 6 without W2)" blackbox 4

finish
