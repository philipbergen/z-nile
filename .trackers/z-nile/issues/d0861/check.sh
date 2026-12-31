#!/usr/bin/env bash
# Acceptance checks for d0861. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/d0861 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0861"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "d0861 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/d0861-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module d0861accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/queue_drawer_overflow_test.go" "$w/queue_drawer_overflow_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/d0861-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      D0861_REPO_ROOT="$ZN_ROOT" D0861_APP_DIR="$ZN_ROOT/z-nile/app" \
        D0861_HARNESS_PATH="$ZN_ROOT/z-nile/tests/tooling/app-page-harness.js" \
        GOTELEMETRY=off GOTOOLCHAIN=local \
        pickman_signal_jail -- go test -count=1 -v -timeout 150s -run "$want" .
  ) >"$log" 2>&1
  rc=$?
  rm -rf "$w"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |\$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 100 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: .gv-queue-drawer stays closed when QF.open is false even with stale claims, stale chip stays visible, and Queue/Hide queue toggles cleanly" \
  run_go_ac '^TestAC1_QueueDrawerClosedByDefaultAndToggles$'
check "AC2: index.html styles .gv-queue-drawer with bounded max-height and overflow-y:auto and .gv-run-controls with flex:none using gold-e tokens only" \
  run_go_ac '^TestAC2_QueueDrawerBoundedCSSAndTokens$'
check "AC3: headless Chrome/Chromium at 1440x900 with 15 expired claims keeps .gv-river visible (height>=360, top<500) both closed and open with zero console errors" \
  run_go_ac '^TestAC3_HeadlessBrowserRiverVisibleWith15ExpiredClaims$'
check "AC4: app-surfaces, app-live, and f0566 godview-run-controls regressions stay green" \
  run_go_ac '^TestAC4_RegressionsGreen$'

finish
