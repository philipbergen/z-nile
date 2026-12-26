#!/usr/bin/env bash
# Acceptance checks for f0755. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0755 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0755"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0755 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/f0755-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module f0755accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/grand_plan_test.go" "$w/grand_plan_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/f0755-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      F0755_REPO_ROOT="$ZN_ROOT" F0755_APP_DIR="$ZN_ROOT/z-nile/app" \
        F0755_HARNESS_PATH="$ZN_ROOT/z-nile/tests/tooling/app-page-harness.js" \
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
    "$PWD/tests/acceptance/f0630/colours.test.mjs" \
    "$PWD/tests/acceptance/f0580/colours.test.mjs" \
    "$PWD/tests/acceptance/f0630/godview.test.mjs" \
    "$PWD/tests/acceptance/f0703/tributary-tiers.test.mjs" \
    "$PWD/tests/acceptance/f0712/godview-elk.test.mjs"
}

check "AC1: exclusive cross-tributary placement orders Blocked, Blocking Critical Path, Running Now, Most Recent by last_run descending, and Done below a green divider" \
  run_go_ac '^TestAC1_ExclusiveCrossTributaryPlacementAndOrdering$'
check "AC2: default grand-plan layout uses responsive 1-3 column grid with zero horizontal scroll, merged tributaries, cross-trib pills, jump clearing filters, and zero DOM measurement" \
  run_go_ac '^TestAC2_ResponsiveGridAndCrossTribPills$'
check "AC3: gold-e light/dark theme tokens keep WCAG contrast, zero purple, zero literal colors or opacity dimming in .gv-*/.gp-* CSS, and clean file:// and http: renders" \
  run_go_ac '^TestAC3_GoldEThemeTokensAndZeroPurple$'
check "AC4: existing live endpoints, 13 god.* slots, and f0482 owner-verified approval wiring remain intact with no new endpoints or browser storage" \
  run_go_ac '^TestAC4_LiveDataAndOwnerWiring$'
check "AC5: existing app-surfaces, app-links, app-live, f0482, colours, f0630, f0703, and f0712 suites pass on z-nile/app" \
  run_existing_suites

finish
