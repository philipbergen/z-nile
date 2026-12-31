#!/usr/bin/env bash
# Acceptance checks for f0873. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0873 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0873"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0873 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/f0873-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module f0873accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/inbox_view_test.go" "$w/inbox_view_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/f0873-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      F0873_REPO_ROOT="$ZN_ROOT" F0873_APP_DIR="$ZN_ROOT/z-nile/app" \
        F0873_HARNESS_PATH="$ZN_ROOT/z-nile/tests/tooling/app-page-harness.js" \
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

check "AC1: pure Go reverse-DAG ranker orders pending approvals, questions, and open-human/guess items deterministically with exact unblocked IDs and rationale" \
  run_go_ac '^TestAC1_ReverseDAGRankerOrderAndRationale$'
check "AC2: GET /api/inbox serves pre-encoded and pre-gzipped ranked JSON with ETag/304 and GET-only Host/Origin guards" \
  run_go_ac '^TestAC2_InboxEndpointPreEncodedPreGzippedAndGuarded$'
check "AC3: #/inbox mounts inside data-view-slot=inbox rendering strictly one top-ranked item with rationale banner and click-to-reveal read-only queue peek" \
  run_go_ac '^TestAC3_InboxViewRendersSingleTopItemAndReadOnlyQueuePeek$'
check "AC4: #/inbox renders full inline explainer, question Option A/B/C cards, and open-to-the-human text without vertical clipping" \
  run_go_ac '^TestAC4_InboxInlinePayloadsAndNoVerticalClipping$'
check "AC5: resolving the focused Inbox item posts to existing /api/approve, /api/answer, or /api/rework and refreshes GET /api/inbox to display the next ranked item" \
  run_go_ac '^TestAC5_InboxActionsRefreshAndAdvanceToNextItem$'
check "AC6: existing app surface checks and internal/web route-guard regressions remain green" \
  run_go_ac '^TestAC6_ExistingAppAndWebRegressionsGreen$'

finish
