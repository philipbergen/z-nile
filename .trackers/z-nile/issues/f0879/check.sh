#!/usr/bin/env bash
# Acceptance checks for f0879. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0879 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0879"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local file=$1 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      GOTELEMETRY=off GOTOOLCHAIN=local pickman_signal_jail -- go test -v -count=1 "$A/$file"
  )
}

check "AC1: #/stats mounts in data-view-slot=stats with executive metric summary strip leaving .gv-stats-pane untouched" \
  env ZN_APP_DIR="$PWD/app" node --test --test-name-pattern="^AC1:" "$A/stats-view-ui.test.mjs"
check "AC2: five-category bottleneck drill-down cards link offending tickets directly to f0875 routes" \
  env ZN_APP_DIR="$PWD/app" node --test --test-name-pattern="^AC2:" "$A/stats-view-ui.test.mjs"
check "AC3: embedded 29x13 explorer reuses stats-views.json, preserves RaftRefusal, uses distinct #stv-* IDs, and refreshes on SSE" \
  env ZN_APP_DIR="$PWD/app" node --test --test-name-pattern="^AC3:" "$A/stats-view-ui.test.mjs"
check "AC4: WCAG 2.1 AA STATS_VIEW_RULES/STATS_VIEW_CSS, zero purple, zero storage/DOM measurement, .gv-stats-pane intact, and zero .luau files" \
  bash -c '
    ! find "$1" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    source "$2" &&
    unformatted=$(gofmt -l "$1") && [[ -z $unformatted ]] &&
    cd "$PWD/go" &&
    ZN_APP_DIR="$PWD/../app" GOTELEMETRY=off GOTOOLCHAIN=local pickman_signal_jail -- go test -v -count=1 "$1/stats_view_hygiene_test.go"
  ' _ "$A" "$FENCE"

finish
