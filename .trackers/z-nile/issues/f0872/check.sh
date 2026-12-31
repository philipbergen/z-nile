#!/usr/bin/env bash
# Acceptance checks for f0872. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0872 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0872"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0872 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/f0872-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module f0872accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/five_view_shell_test.go" "$w/five_view_shell_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/f0872-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      F0872_REPO_ROOT="$ZN_ROOT" F0872_APP_DIR="$ZN_ROOT/z-nile/app" \
        F0872_HARNESS_PATH="$ZN_ROOT/z-nile/tests/tooling/app-page-harness.js" \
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
  run_go_ac '^TestAC5_GoldETokensAndExistingAppSuites$' || return 1
  node "$PWD/tests/tooling/app-surfaces.node.js" "$PWD/app" "$ZN_ROOT" || return 1
  node "$PWD/tests/tooling/app-links.node.js" "$PWD/app" || return 1
  node "$PWD/tests/tooling/app-live.node.js" "$PWD/app" || return 1
  ZN_APP_DIR="$PWD/app" ZN_ROOT="$ZN_ROOT" node --test \
    "$PWD/tests/acceptance/f0630/colours.test.mjs" \
    "$PWD/tests/acceptance/f0630/godview.test.mjs"
}

check "AC1: persistent single-row top navigation bar routes all five views with #/god alias, live indicator, and manual Refresh button" \
  run_go_ac '^TestAC1_TopNavRoutesAndAlias$'
check "AC2: keyboard shortcuts (g p/i/o/s/r and 1-5) switch views and ignore editable elements and modifiers" \
  run_go_ac '^TestAC2_KeyboardNavigationAndEditableGuard$'
check "AC3: all five view containers remain mounted with empty non-plan mount slots, live Inbox badge, hidden Outbox badge, and preserved Grand Plan DOM" \
  run_go_ac '^TestAC3_MountSlotsAndBadges$'
check "AC4: headless Chromium confirms zero network requests on view switch, preserved Grand Plan DOM, and < 100 ms switch latency" \
  run_go_ac '^TestAC4_HeadlessChromiumZeroRefetchAndSub100msSwitch$'
check "AC5: clickable HTML mockup, gold-e CSS tokens without new colors or purple, and existing app suites stay green" \
  run_ac5_suites

finish
