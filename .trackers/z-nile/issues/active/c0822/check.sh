#!/usr/bin/env bash
# Acceptance checks for c0822. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0822 after it
A="$HERE/acceptance"
SEQ=0
if [[ -d $A ]]; then
  SEQ=1
else
  A="$PWD/tests/acceptance/c0822"
fi
FENCE="$PWD/lib/fence.sh"

resolve_f0755_spec() {
  local p="$PWD/tests/acceptance/f0755/grand_plan_test.go"
  if [[ -f $p ]]; then
    printf '%s\n' "$p"
    return 0
  fi
  local d
  d="$("$ZN_ROOT/zn" find f0755)" || return 1
  p="$PWD/$d/acceptance/grand_plan_test.go"
  [[ -f $p ]] || { echo "missing f0755 grand_plan_test.go at $p" >&2; return 1; }
  printf '%s\n' "$p"
}

run_go_ac() {
  local want=$1 name log rc unformatted w f0755_spec
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0822 acceptance must hold no .luau files"; return 1; }
  f0755_spec="$(resolve_f0755_spec)" || return 1
  w="$PWD/.cache/c0822-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module c0822accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/svg_overlay_narrow_test.go" "$w/svg_overlay_narrow_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0822-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      C0822_REPO_ROOT="$ZN_ROOT" C0822_SEQUESTERED="$SEQ" C0822_F0755_SPEC="$f0755_spec" \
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

run_suites() {
  local rc=0 f0755_spec w log
  f0755_spec="$(resolve_f0755_spec)" || return 1
  ZN_APP_DIR="$PWD/app" ZN_ROOT="$ZN_ROOT" node --test \
    "$PWD/tests/acceptance/f0588/list.test.mjs" \
    "$PWD/tests/acceptance/f0630/godview.test.mjs" \
    "$PWD/tests/acceptance/f0703/tributary-tiers.test.mjs" || rc=$?
  ((rc == 0)) || return "$rc"
  node "$PWD/tests/tooling/app-live.node.js" "$PWD/app" || return 1
  w="$PWD/.cache/c0822-f0755-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module f0755check\n\ngo 1.24\n' >"$w/go.mod"
  cp "$f0755_spec" "$w/grand_plan_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0822-f0755.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      F0755_REPO_ROOT="$ZN_ROOT" F0755_APP_DIR="$ZN_ROOT/z-nile/app" \
        F0755_HARNESS_PATH="$ZN_ROOT/z-nile/tests/tooling/app-page-harness.js" \
        GOTELEMETRY=off GOTOOLCHAIN=local \
        pickman_signal_jail -- go test -count=1 -v -timeout 120s -run '^TestAC2_ResponsiveGridAndCrossTribPills$' .
  ) >"$log" 2>&1
  rc=$?
  rm -rf "$w"
  if ((rc != 0)) || ! grep -qE -- '^--- PASS: TestAC2_ResponsiveGridAndCrossTribPills( |$)' "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 100 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: all five DOM-measurement checks allow getBoundingClientRect solely inside a single measureSvgOverlayLines function placed after function install(" \
  run_go_ac '^TestAC1_AllowedInOverlayHelperOnly$'
check "AC2: all five DOM-measurement checks fail closed on getBoundingClientRect outside the helper body and on offsetHeight, offsetTop, clientHeight, or ResizeObserver anywhere" \
  run_go_ac '^TestAC2_RejectsMeasurementsOutsideHelper$'
check "AC3: done/f0588/check.sh L= and done/f0630/check.sh G= match masked digests, C= is unchanged, and no undeclared production or harness file changes" \
  run_go_ac '^TestAC3_DigestsAndNoProdChanges$'
check "AC4: narrowed f0588, f0630, f0703, app-live, and f0755 AC2 checks pass on unchanged z-nile/app" \
  run_suites

finish
