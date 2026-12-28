#!/usr/bin/env bash
# Acceptance checks for c0821. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0821 after it
A="$HERE/acceptance"
SEQ=0
if [[ -d $A ]]; then
  SEQ=1
else
  A="$PWD/tests/acceptance/c0821"
fi
FENCE="$PWD/lib/fence.sh"
F0755_SPEC="$PWD/tests/acceptance/f0755/grand_plan_test.go"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0821 acceptance must hold no .luau files"; return 1; }
  [[ -f $F0755_SPEC ]] || { echo "missing f0755 grand_plan_test.go at $F0755_SPEC"; return 1; }
  w="$PWD/.cache/c0821-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module c0821accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/band_order_narrow_test.go" "$w/band_order_narrow_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0821-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      C0821_REPO_ROOT="$ZN_ROOT" C0821_SEQUESTERED="$SEQ" C0821_F0755_SPEC="$F0755_SPEC" \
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

run_f0755_suite() {
  local w log rc
  [[ -f $F0755_SPEC ]] || { echo "missing f0755 grand_plan_test.go at $F0755_SPEC"; return 1; }
  w="$PWD/.cache/c0821-f0755-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module f0755check\n\ngo 1.24\n' >"$w/go.mod"
  cp "$F0755_SPEC" "$w/grand_plan_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0821-f0755.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      F0755_REPO_ROOT="$ZN_ROOT" F0755_APP_DIR="$ZN_ROOT/z-nile/app" \
        F0755_HARNESS_PATH="$ZN_ROOT/z-nile/tests/tooling/app-page-harness.js" \
        GOTELEMETRY=off GOTOOLCHAIN=local \
        pickman_signal_jail -- go test -count=1 -v -timeout 120s .
  ) >"$log" 2>&1
  rc=$?
  rm -rf "$w"
  if ((rc != 0)) || ! grep -qE -- '^--- PASS: TestAC1_ExclusiveCrossTributaryPlacementAndOrdering( |$)' "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 100 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: grand_plan_test.go AC1 accepts both f0755 5-band mode (with R.god.PLACEMENTS pinned) and 6-band mode when data-gp-section=\"ready\" is present (without locking R.god.PLACEMENTS internals)" \
  run_go_ac '^TestAC1_AcceptsFiveAndSixBandModes$'
check "AC2: grand_plan_test.go AC1 fails closed on out-of-order bands, unknown section names, misplaced Done divider, duplicate or missing tributaries, terminal-only leaks, inverted done order, and invalid 5-band R.god.PLACEMENTS" \
  run_go_ac '^TestAC2_RejectsInvalidBandOrderAndInvariants$'
check "AC3: only grand_plan_test.go TestAC1 changes, TestAC2 through TestAC4 remain present, and z-nile/app, z-nile/go, and done/f0755/check.sh are untouched" \
  run_go_ac '^TestAC3_NoProdChangesAndKeptTests$'
check "AC4: narrowed f0755/grand_plan_test.go passes all four tests on unchanged z-nile/app" \
  run_f0755_suite

finish
