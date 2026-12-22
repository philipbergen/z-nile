#!/usr/bin/env bash
# Acceptance checks for f0712. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0712 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0712"
FENCE="$PWD/lib/fence.sh"

run_ui_ac() {
  local ac=$1
  ZN_APP_DIR="$PWD/app" node --test --test-name-pattern "^$ac:" "$A/godview-elk.test.mjs"
}

run_go_ac() {
  local want=$1 log rc unformatted w
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0712 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/f0712-go-$$"
  rm -rf "$w"
  mkdir -p "$w" && cp -R go/. "$w/" && cp "$A/api_test.go" "$w/internal/web/f0712_api_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/f0712-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (source "$FENCE" && cd "$w" && GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" ./internal/web) >"$log" 2>&1
  rc=$?
  rm -rf "$w"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac3() {
  run_go_ac '^TestF0712AC3_' && run_ui_ac AC3
}

check_regressions() {
  local unformatted
  node "$PWD/tests/tooling/app-surfaces.node.js" "$PWD/app" "$ZN_ROOT" &&
    node "$PWD/tests/tooling/app-live.node.js" "$PWD/app" &&
    node "$PWD/tests/tooling/app-links.node.js" "$PWD/app" &&
    node "$PWD/tests/tooling/app-md.node.js" "$PWD/app" &&
    node "$PWD/tests/acceptance/f0483/setup-ui.node.js" "$PWD/app" &&
    ZN_APP_DIR="$PWD/app" node --test "$PWD/tests/acceptance/f0630/colours.test.mjs" &&
    ZN_APP_DIR="$PWD/app" node --test "$PWD/tests/acceptance/f0630/godview.test.mjs" &&
    ZN_APP_DIR="$PWD/app" node --test "$PWD/tests/acceptance/f0703/tributary-tiers.test.mjs" &&
    unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] &&
    (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/web ./internal/trackerindex ./internal/cmd/livefacts ./internal/cmd/board ./internal/livecmd ./internal/modtest)
}

check "AC1: 6-rung classifier separates Future and Backlog, keeps 5-tier helper compatible, supports Done Related/All/Hide toggles, and runs per-tributary ELK layered DOWN orthogonal layout with zero dangling endpoints" run_ui_ac AC1
check "AC2: cross-tributary Teleport Placeholders and Linkbacks render below source/above target with round-trip jump, Cross: Portals/Lines toggle, userSpaceOnUse arrowhead, and removable filter pills" run_ui_ac AC2
check "AC3: enriched /api/units emits validated design_stage/has_questions/has_open_human/open_human with weak-ETag 304 and Outbox deduplicates Questions & Open Rulings, Blocking, and Opportunistic groups" ac3
check "AC4: read-only GET /api/item/<id> enforces guards, returns full unclipped sections/specs/reviews/refutes/guesses/open_human/approval/rework/member_items capped at 64 KiB, and issues weak ETags" run_go_ac '^TestF0712AC4_'
check "AC5: live 5-tab Item Sidepane fetches /api/item/<id> with full unclipped sections, switches all 5 tabs, keeps mock slots mounted, and falls back to /api/units" run_ui_ac AC5
check "AC6: app tooling checks, f0483/f0630/f0703 promoted tests, and z-nile/go hygiene and affected Go tests pass with zero overrides" check_regressions

finish
