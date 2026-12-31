#!/usr/bin/env bash
# Acceptance checks for d0863. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/d0863 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0863"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "d0863 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/d0863-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module d0863accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/sidepane_layout_test.go" "$w/sidepane_layout_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/d0863-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      D0863_REPO_ROOT="$ZN_ROOT" D0863_APP_DIR="$ZN_ROOT/z-nile/app" \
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

check "AC1: desktop @media (min-width:1025px) places open non-expanded .gv-sidepane in flow with matched right track for both actions states and hides .gv-outbox" \
  run_go_ac '^TestAC1_DesktopOpenSidepaneInFlowMatchedTrack$'
check "AC2: closed 336px track, expanded 60vw overlay, sidepane scroll/code rules, narrow 1024px layout, and gold-e token discipline are preserved" \
  run_go_ac '^TestAC2_ClosedExpandedNarrowAndTokensPreserved$'
check "AC3: app-surfaces, app-live, and f0630 colours regressions stay green" \
  run_go_ac '^TestAC3_RegressionsGreen$'

finish
