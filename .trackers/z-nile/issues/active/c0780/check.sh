#!/usr/bin/env bash
# Acceptance checks for c0780. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0780 after it
A="$HERE/acceptance"
SEQ=0
if [[ -d $A ]]; then
  SEQ=1
else
  A="$PWD/tests/acceptance/c0780"
fi
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0780 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/c0780-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module c0780accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/godview_narrow_test.go" "$w/godview_narrow_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0780-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      C0780_REPO_ROOT="$ZN_ROOT" C0780_SEQUESTERED="$SEQ" GOTELEMETRY=off GOTOOLCHAIN=local \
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

run_suites() {
  local rc=0
  ZN_APP_DIR="$PWD/app" ZN_ROOT="$ZN_ROOT" node --test \
    "$PWD/tests/acceptance/f0630/godview.test.mjs" \
    "$PWD/tests/acceptance/f0703/tributary-tiers.test.mjs" \
    "$PWD/tests/acceptance/f0712/godview-elk.test.mjs" || rc=$?
  ((rc == 0)) || return "$rc"
  lune run tests/run -- "$PWD/tests/acceptance/c0705/narrowed.spec.luau"
}

check "AC1: godview.test.mjs accepts non-empty live slots (god.run-controls, god.outbox-staged, god.sidepane-explainer, god.sidepane-run, god.stats), rejects empty live slots, keeps unreplaced mocks strict, and retargets AC12 m-iso to god.bundling" \
  run_go_ac '^TestAC1_LiveSlotsAndMutantRetarget$'
check "AC2: f0630 AC4, f0703 AC2-AC5, and f0712 AC1-AC2 accept valid Grand Plan 1-3 column grids while rejecting invalid 4-column grids" \
  run_go_ac '^TestAC2_GrandPlanGridModeAndNegativeLayoutChecks$'
check "AC3: c0705/narrowed.spec.luau pins if (runMark) { with kept AC5 anchors intact, done/f0630/check.sh refreshes only G=, and no undeclared production or harness file changes" \
  run_go_ac '^TestAC3_C0705PinAndDigestAndBlastRadius$'
check "AC4: narrowed f0630, f0703, f0712, and c0705 suites all pass on z-nile/app" \
  run_suites

finish
