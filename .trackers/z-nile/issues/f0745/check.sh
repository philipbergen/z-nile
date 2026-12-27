#!/usr/bin/env bash
# Acceptance checks for f0745. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0745 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0745"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0745 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/f0745-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module f0745accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/temporal_god_view_test.go" "$w/temporal_god_view_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/f0745-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      F0745_REPO_ROOT="$ZN_ROOT" F0745_APP_DIR="$ZN_ROOT/z-nile/app" \
        F0745_HARNESS_PATH="$ZN_ROOT/z-nile/tests/tooling/app-page-harness.js" \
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
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0745 acceptance must hold no .luau files"; return 1; }
  node - "$PWD/app" "$PWD/tests/tooling/app-page-harness.js" <<'NODE' || return 1
"use strict";
const assert = require("node:assert/strict");
const vm = require("node:vm");
const H = require(process.argv[3]);
const dir = process.argv[2];
const { page, live } = H.readApp(dir);
for (const ban of ["getBoundingClientRect", "offsetHeight", "offsetTop", "clientHeight", "ResizeObserver"]) {
  assert.ok(!live.includes(ban), "live.js must not call DOM measurement API " + ban);
}
assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(live), "live.js must not use browser storage");
const COLOUR_LIT = /(?:^|[^&\w/])#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\(/;
const PURPLE_NAME = /\b(?:purple|violet|indigo|magenta|fuchsia|lavender|orchid|plum)\b/i;
const styleText = page.slice(page.indexOf("<style"), page.indexOf("</style>"));
const rules = Array.from(styleText.matchAll(/([^{}]+)\{([^{}]*)\}/g))
  .map(m => [m[1].trim(), m[2]])
  .filter(([sel]) => /\.(gv|gp)-/.test(sel));
for (const [sel, body] of rules) {
  assert.ok(!COLOUR_LIT.test(body), sel + " must use theme tokens, not literal colors");
  assert.ok(!PURPLE_NAME.test(body), sel + " must not name purple");
  assert.ok(!/\bopacity\s*:|\bfilter\s*:/.test(body), sel + " must not dim with opacity or filter");
}
const h = H.loadPage({ dir, protocol: "http:", hash: "#/god", live: true, now: Date.parse("2026-12-27T12:00:00Z"), facts: {} });
const gvCss = String(vm.runInContext("LiveApp.GV_CSS", h.box) || "");
assert.ok(!COLOUR_LIT.test(gvCss) && !PURPLE_NAME.test(gvCss), "LiveApp.GV_CSS has zero literal colors and zero purple");
NODE
  node "$PWD/tests/tooling/app-surfaces.node.js" "$PWD/app" "$ZN_ROOT" || return 1
  node "$PWD/tests/tooling/app-links.node.js" "$PWD/app" || return 1
  node "$PWD/tests/tooling/app-live.node.js" "$PWD/app" || return 1
  node "$PWD/tests/acceptance/f0482/app-owner-ui.node.js" "$PWD/app" || return 1
  ZN_APP_DIR="$PWD/app" ZN_ROOT="$ZN_ROOT" node --test \
    "$PWD/tests/acceptance/f0630/colours.test.mjs" \
    "$PWD/tests/acceptance/f0580/colours.test.mjs" \
    "$PWD/tests/acceptance/f0630/godview.test.mjs" \
    "$PWD/tests/acceptance/f0703/tributary-tiers.test.mjs" \
    "$PWD/tests/acceptance/f0712/godview-elk.test.mjs" || return 1
  local unfmt
  unfmt="$(gofmt -l "$PWD/go/internal/trackerindex" "$PWD/go/internal/web")" || return 1
  if [[ -n $unfmt ]]; then
    echo "gofmt needed: $unfmt" >&2
    return 1
  fi
  (cd "$PWD/go" && GOTELEMETRY=off go vet ./internal/trackerindex ./internal/web) || return 1
  (cd "$PWD/go" && GOTELEMETRY=off go run ./cmd/sigguard ./internal/trackerindex && GOTELEMETRY=off go run ./cmd/sigguard ./internal/web) || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off GOTOOLCHAIN=local pickman_signal_jail -- go test -count=1 ./internal/trackerindex ./internal/web) || return 1
}

check "AC1: Grand Plan renders the 6-band vertical time axis (Running -> Blocked -> Blocking -> Ready -> Most Recent -> Done) with per-card deadline drift and urgency cues and neutral badges on completed tributaries" \
  run_go_ac '^TestAC1_SixBandVerticalAxisAndDeadlines$'
check "AC2: Tributary cards and unit nodes display POC, assignees, and worked-by handles, and all five fast filters (waiting on approval, risk tier, assignee, POC, worked by) compose deterministically and reset cleanly" \
  run_go_ac '^TestAC2_OwnershipAndFiveFastFilters$'
check "AC3: Approval Walkthrough mode inside God View sidepane steps through f0744 decision records (including raft members, sentinel, and parse errors) with one-click links to full design and diff and Back-to-walkthrough navigation, without adding a 6th sidepane tab or second view" \
  run_go_ac '^TestAC3_ApprovalWalkthroughAndOneClickLinks$'
check "AC4: trackerindex and web/units.go expose and sanitize worked_by and decisions metadata (using internal/decisions.Parse, omitempty, fail-closed errors) without adding new HTTP routes" \
  run_go_ac '^TestAC4_BackendWorkedByAndDecisionsExposure$'
check "AC5: Gold-e light/dark theme tokens, zero purple, zero literal colors, zero DOM measurement, zero browser storage, Go hygiene checks, and existing app/trackerindex/web suites pass" \
  run_ac5_suites

finish
