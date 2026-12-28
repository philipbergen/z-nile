#!/usr/bin/env bash
# Acceptance checks for f0843. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0843 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0843"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0843 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/f0843-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module f0843accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/sidepane_explainer_full_test.go" "$w/sidepane_explainer_full_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/f0843-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      F0843_REPO_ROOT="$ZN_ROOT" F0843_APP_DIR="$ZN_ROOT/z-nile/app" \
        F0843_HARNESS_PATH="$ZN_ROOT/z-nile/tests/tooling/app-page-harness.js" \
        GOTELEMETRY=off GOTOOLCHAIN=local \
        pickman_signal_jail -- go test -count=1 -v -timeout 150s -run "$want" .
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

check "AC1: GET /explainer/<id> serves ticket explainer.html with strict no-script CSP, security headers, ETag/304, and 404/405/403 guards" \
  run_go_ac '^TestAC1_ExplainerRouteServesWithStrictCSPAndGuards$'
check "AC2: has_explainer is exposed on /api/units and /api/item/<id> (including done tickets and raft members) and renders a direct link only when present with no missing indicator" \
  run_go_ac '^TestAC2_HasExplainerExposedAndLinkedOnlyWhenPresent$'
check "AC3: /api/item/<id> returns unclipped doc_sections for every top-level heading (ignoring fenced headings) and keeps specs[] 64 KiB cap per f0712" \
  run_go_ac '^TestAC3_ItemJSONReturnsAllUnclippedDocSections$'
check "AC4: Grand Plan item sidepane renders all doc_sections and full approval hash without ellipsis truncation or max-height clipping" \
  run_go_ac '^TestAC4_SidepaneRendersCompleteTicketWithoutTruncationCSS$'
check "AC5: sidepane header toggle switches data-expanded between default width and 60vw across views, survives tab switches and repaints, resets on close, and uses zero storage" \
  run_go_ac '^TestAC5_SidepaneExpandTo60PercentToggle$'
check "AC6: existing app regression suites pass on z-nile/app" \
  run_go_ac '^TestAC6_RegressionsAndRoutesGreen$'

finish