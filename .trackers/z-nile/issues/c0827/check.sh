#!/usr/bin/env bash
# Acceptance checks for c0827. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/c0827 after it
A="$HERE/acceptance"
SEQ=0
if [[ -d $A ]]; then
  SEQ=1
else
  A="$PWD/tests/acceptance/c0827"
fi
FENCE="$PWD/lib/fence.sh"
C0821_SPEC="$PWD/tests/acceptance/c0821/band_order_narrow_test.go"
F0755_SPEC="$PWD/tests/acceptance/f0755/grand_plan_test.go"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0827 acceptance must hold no .luau files"; return 1; }
  [[ -f $C0821_SPEC ]] || { echo "missing c0821 band_order_narrow_test.go at $C0821_SPEC"; return 1; }
  [[ -f $F0755_SPEC ]] || { echo "missing f0755 grand_plan_test.go at $F0755_SPEC"; return 1; }
  w="$PWD/.cache/c0827-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module c0827accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/gv_placements_narrow_test.go" "$w/gv_placements_narrow_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0827-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      C0827_REPO_ROOT="$ZN_ROOT" C0827_SEQUESTERED="$SEQ" \
        C0827_C0821_SPEC="$C0821_SPEC" C0827_F0755_SPEC="$F0755_SPEC" \
        GOTELEMETRY=off GOTOOLCHAIN=local \
        pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "$want" .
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

check "AC1: band_order_narrow_test.go TestAC1 passes on both 5-band and 6-band f0745-style apps and fails closed when the Object.freeze GV_PLACEMENTS declaration is missing or duplicated" \
  run_go_ac '^TestAC1_PassesOnFiveAndSixBandAppsAndFailsClosed$'
check "AC2: band_order_narrow_test.go TestAC2 passes all 8 negative subtests (including 5-band wrong R.god.PLACEMENTS) on both 5-band and 6-band f0745-style apps" \
  run_go_ac '^TestAC2_RejectsInvalidInvariantsOnFiveAndSixBandApps$'
check "AC3: c0821 TestAC3 and all four f0755 grand_plan_test.go tests stay green, and only band_order_narrow_test.go changes (no edits to z-nile/app, z-nile/go, or f0755)" \
  run_go_ac '^TestAC3_KeptTestsAndF0755GreenAndScopedDiff$'

finish