#!/usr/bin/env bash
# Acceptance checks for c0833. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/c0833 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0833"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

blackbox() {
  local n=$1 log rc unfmt cache
  unfmt=$(gofmt -l "$A/c0833_test.go") || return 1
  if [[ -n $unfmt ]]; then
    echo "FAIL: gofmt needed: $unfmt"
    return 1
  fi
  if [[ -n $(find "$A" -name '*.luau') ]]; then
    echo "FAIL: c0833 acceptance must hold no .luau files"
    return 1
  fi
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache" || return 1
  log=$(mktemp "$PWD/.cache/c0833-ac$n.XXXXXX") || return 1
  # Do not override TMPDIR for go test: cmd/znlive creates Unix sockets under TMPDIR and must stay under sun_path.
  (source "$FENCE" && cd "$PWD/go" && GOCACHE="$cache" GOTELEMETRY=off GOTOOLCHAIN=local C0833_TOP="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "^TestC0833AC${n}_" "$A/c0833_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestC0833AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: cmd/znlive r.env() and starter() use only ZN_LIVE_CALL_BUDGET=20 and hardened tests pass" blackbox 1
check "AC2: internal/livecmd TestMain sets ZN_LIVE_CALL_BUDGET=20, notify waits are >= 10s (negative checks <= 500ms), TestOpenURLOutsideCallBudgetAndBounded pre-warms app with widened slow-open budget, and tests pass" blackbox 2
check "AC3: production 2s defaults stay unchanged, autostart.go honors ZN_LIVE_CALL_BUDGET > 2s with last-entry-wins lookup (TestAutostartBudget), and TestOneShotBudgetEndsAStoppedDaemonCall clears ZN_LIVE_CALL_BUDGET=" blackbox 3

finish
