#!/usr/bin/env bash
# Acceptance checks for f0883. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/f0883 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0883"
FENCE="$PWD/lib/fence.sh"

run_go_pkg_ac() {
  local file=$1 pkg=$2 pat=$3 unformatted w rc
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  w="$PWD/.cache/f0883-go-$$-$RANDOM"
  rm -rf "$w"
  mkdir -p "$w" && cp -R go/. "$w/" && cp "$A/$file" "$w/$pkg/f0883_ac_$file"
  rc=$?
  if [[ $rc == 0 ]]; then
    (
      source "$FENCE" &&
        cd "$w" &&
        GOTELEMETRY=off GOTOOLCHAIN=local pickman_signal_jail -- go test -v -count=1 -run "$pat" "./$pkg"
    )
    rc=$?
  fi
  rm -rf "$w"
  return "$rc"
}

ac4() {
  env ZN_APP_DIR="$PWD/app" node --test "$A/ui_targets_and_charts.test.mjs" || return 1
  node "$PWD/tests/tooling/app-surfaces.node.js" "$PWD/app" "$ZN_ROOT"
}

ac5() {
  ! find "$A" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . || { echo "f0883 acceptance must hold no .luau files"; return 1; }
  local unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      ZN_ROOT="$ZN_ROOT" F0883_ITEM_DIR="$HERE" GOTELEMETRY=off GOTOOLCHAIN=local \
        pickman_signal_jail -- go test -v -count=1 "$A/hygiene_test.go"
  ) || return 1
  node "$PWD/tests/tooling/app-visual.node.js" "$PWD/app" --hash "#/stats" || return 1
  node "$PWD/tests/tooling/app-visual.node.js" "$PWD/app" --hash "#/reports"
}

check "AC1: [targets] in z-nile/settings.toml is parsed and validated by host.ParseSettings with defaults and strict error checks" \
  run_go_pkg_ac targets_settings_test.go internal/host '^TestAC1_'
check "AC2: leadtime decomposes idle time into BlockedWait, AIWait (quota + fan-out), HumanWait, and UnknownWait without altering Buckets" \
  run_go_pkg_ac leadtime_waits_test.go internal/leadtime '^TestAC2_'
check "AC3: stats computes independent wait-to-active ratios, 33/33/33 stage distribution, and first-class gate/blocked/AI-fanout bottlenecks" \
  run_go_pkg_ac stats_and_reports_targets_test.go internal/stats '^TestAC3_'
check "AC4: #/stats and #/reports render wait ratios, stage mix, test/blocked/AI blockers, and report SVG Y-axis scales with zero purple" \
  ac4
check "AC5: Real headless browser visual check passes on #/stats and #/reports, mockup exists, and Go hygiene holds" \
  ac5

finish
