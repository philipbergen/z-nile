#!/usr/bin/env bash
# Acceptance checks for f0756. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0756 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0756"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0756 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/f0756-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module f0756accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/cfd_metrics_test.go" "$w/cfd_metrics_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/f0756-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      F0756_REPO_ROOT="$ZN_ROOT" F0756_APP_DIR="$ZN_ROOT/z-nile/app" \
        F0756_HARNESS_PATH="$ZN_ROOT/z-nile/tests/tooling/app-page-harness.js" \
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

run_existing_suites() {
  node "$PWD/tests/tooling/app-surfaces.node.js" "$PWD/app" "$ZN_ROOT" || return 1
  node "$PWD/tests/tooling/app-links.node.js" "$PWD/app" || return 1
  node "$PWD/tests/tooling/app-live.node.js" "$PWD/app" || return 1
  node "$PWD/tests/acceptance/f0482/app-owner-ui.node.js" "$PWD/app" || return 1
  ZN_APP_DIR="$PWD/app" ZN_ROOT="$ZN_ROOT" node --test \
    "$PWD/tests/acceptance/f0580/colours.test.mjs" \
    "$PWD/tests/acceptance/f0630/colours.test.mjs"
}

check "AC1: pure CFD_LAYERS, buildCfdSeries, and estimatePhaseHours produce deterministic ticket-conserving 6-layer series ending at live classifyRung counts and non-negative synthesized phase hours" \
  run_go_ac '^TestAC1_PureCfdAndPhaseHelpers$'
check "AC2: each Grand Plan tributary card renders a 6-layer stacked-area CFD SVG, wrapping live-count legend, and 4-cell phase-hours grid visibly labeled as estimated/synthesized" \
  run_go_ac '^TestAC2_CardCfdLegendAndEstimatedPhaseHours$'
check "AC3: :root and dark theme define all 6 non-purple --cfd-* tokens and .gp-cfd-*/.gp-phase-*/.gp-est-* CSS uses theme tokens only with zero literal colors, purple names, or opacity dimming" \
  run_go_ac '^TestAC3_CfdTokensAndThemeCompliance$'
check "AC4: Grand Plan CFD and phase hours add zero new HTTP endpoints, zero browser storage, zero DOM measurement APIs, and render cleanly in light and dark themes" \
  run_go_ac '^TestAC4_NoNewEndpointsStorageOrDomMeasure$'
check "AC5: existing app-surfaces, app-links, app-live, f0482, f0580/colours, and f0630/colours suites pass on z-nile/app" \
  run_existing_suites

finish
