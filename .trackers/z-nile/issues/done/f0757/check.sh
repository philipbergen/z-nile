#!/usr/bin/env bash
# Acceptance checks for f0757. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0757 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0757"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0757 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/f0757-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module f0757accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/actions_drawer_test.go" "$w/actions_drawer_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/f0757-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      F0757_REPO_ROOT="$ZN_ROOT" F0757_APP_DIR="$ZN_ROOT/z-nile/app" \
        F0757_HARNESS_PATH="$ZN_ROOT/z-nile/tests/tooling/app-page-harness.js" \
        GOTELEMETRY=off GOTOOLCHAIN=local \
        pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "$want" .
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

check "AC1: Collapsible left Actions drawer lists approvals, questions, and real staged.md landings with filter pills, N act badges, and isolated SVG overlay measurement" \
  run_go_ac '^TestAC1_ActionsDrawerFiltersBadgesAndMeasureBoundary$'
check "AC2: Actions drawer renders f0482 owner-verified 1-click actions only with active owner token and zero browser storage" \
  run_go_ac '^TestAC2_OwnerActionsAndReadOnlyIsolation$'
check "AC3: Lines Hover/Bus toggle and fixed 18px 45-degree stub SVG overlay connect only left Actions drawer cards to target tributary top-left corners" \
  run_go_ac '^TestAC3_HoverBusToggleAnd18pxCorner45Overlay$'
check "AC4: Actions drawer and SVG overlay CSS use gold-e tokens only with WCAG contrast, zero purple, zero opacity dimming, and clean light/dark renders" \
  run_go_ac '^TestAC4_GoldETokensContrastZeroPurpleAndCleanRenders$'

finish
