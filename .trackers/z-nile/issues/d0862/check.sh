#!/usr/bin/env bash
# Acceptance checks for d0862. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/d0862 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0862"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "d0862 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/d0862-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module d0862accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/overlay_line_clip_test.go" "$w/overlay_line_clip_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/d0862-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      D0862_REPO_ROOT="$ZN_ROOT" D0862_APP_DIR="$ZN_ROOT/z-nile/app" \
        D0862_HARNESS_PATH="$ZN_ROOT/z-nile/tests/tooling/app-page-harness.js" \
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

check "AC1: Overlay SVG is layered below chrome with overflow:hidden and clips connector paths to .gv-river via #gp-river-clip" \
  run_go_ac '^TestAC1_OverlayClippedToRiverAndBelowChrome$'
check "AC2: Off-screen vertical tributary targets are omitted instead of clamping ty to vr.top + 12..vr.bottom - 12" \
  run_go_ac '^TestAC2_OffscreenVerticalTargetsOmittedNoClamp$'
check "AC3: Hover connector line is suppressed when the open sidepane selects a different item than the hovered card" \
  run_go_ac '^TestAC3_HoverSuppressedWhenDifferentSidepaneItemSelected$'
check "AC4: Existing f0757 geometry, measureSvgOverlayLines boundary, app-live.node.js, and app-surfaces.node.js remain green" \
  run_go_ac '^TestAC4_ExistingOverlayAndGoldERegressionsPreserved$'

finish
