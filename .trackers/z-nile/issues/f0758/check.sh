#!/usr/bin/env bash
# Acceptance checks for f0758. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0758 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0758"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0758 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/f0758-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module f0758accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/sidebar_detail_test.go" "$w/sidebar_detail_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/f0758-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      F0758_REPO_ROOT="$ZN_ROOT" F0758_APP_DIR="$ZN_ROOT/z-nile/app" \
        F0758_HARNESS_PATH="$ZN_ROOT/z-nile/tests/tooling/app-page-harness.js" \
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

run_ac5_suites() {
  run_go_ac '^TestAC5_GoldETokensAndNoDomMeasurement$' || return 1
  node "$PWD/tests/tooling/app-surfaces.node.js" "$PWD/app" "$ZN_ROOT" || return 1
  node "$PWD/tests/tooling/app-links.node.js" "$PWD/app" || return 1
  node "$PWD/tests/tooling/app-live.node.js" "$PWD/app" || return 1
  node "$PWD/tests/acceptance/f0482/app-owner-ui.node.js" "$PWD/app" || return 1
  ZN_APP_DIR="$PWD/app" ZN_ROOT="$ZN_ROOT" node --test \
    "$PWD/tests/acceptance/f0630/colours.test.mjs" \
    "$PWD/tests/acceptance/f0580/colours.test.mjs" \
    "$PWD/tests/acceptance/f0630/godview.test.mjs" \
    "$PWD/tests/acceptance/f0703/tributary-tiers.test.mjs" \
    "$PWD/tests/acceptance/f0712/godview-elk.test.mjs"
}

check "AC1: tributary drill-down opens from card header or Details button with existing purpose, rafts, loose tickets, cross-trib deps, no overflow or clipping, and preserved filter links" \
  run_go_ac '^TestAC1_TributaryDrillDownContentAndNoOverflow$'
check "AC2: raft and ticket drill-down shows Problem/Solution/Theme, metadata, dependencies, and untruncated clickable reverse unblocks" \
  run_go_ac '^TestAC2_NavigableRaftAndTicketDetailWithThemeAndUnblocks$'
check "AC3: Back button at the top restores originating tributary list and saved scrollTop across single-hop and multi-hop drill-downs and resets cleanly on close, Escape, or direct river clicks" \
  run_go_ac '^TestAC3_BackButtonRestoresTribAndScroll$'
check "AC4: /api/item/<id> serves raft ## Theme as optional theme field without changing /api/units or /api/themes" \
  run_go_ac '^TestAC4_ItemJSONServesRaftTheme$'
check "AC5: gold-e tokens, zero purple, zero DOM measurement, zero storage, and existing app suites pass on z-nile/app" \
  run_ac5_suites

finish
