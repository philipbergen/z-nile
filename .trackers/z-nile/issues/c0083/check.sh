#!/usr/bin/env bash
# Acceptance checks for c0083. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0083 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0083"

run_go_ac() {
  local want=$1 file=$2 unfmt log rc
  unfmt=$(gofmt -l "$A"/*.go) || return 1
  [[ -z $unfmt ]] || { echo "gofmt: $unfmt"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0083 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0083-ac.XXXXXX") || return 1
  (cd go && GOTELEMETRY=off C0083_TOP="$ZN_ROOT" pickman_signal_jail -- go test -v -count=1 -timeout 120s -run "$want" "$A/$file") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- '^--- PASS: TestAC' "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    cat "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

run_go_overlay_ac() {
  local want=$1 unfmt go_dir w rc
  unfmt=$(gofmt -l "$A"/*.go) || return 1
  [[ -z $unfmt ]] || { echo "gofmt: $unfmt"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0083 acceptance must hold no .luau files"; return 1; }
  go_dir="$(cd go && pwd -P)" || return 1
  w="$(pwd -P)/.cache/c0083-go-$$-$RANDOM"
  mkdir -p "$w" || return 1
  printf '{"Replace":{"%s":"%s"}}\n' "$go_dir/internal/watchmap/c0083_ac5_watchmap_test.go" "$A/ac5_watchmap_test.go" >"$w/overlay.json"
  (cd "$go_dir" && GOTELEMETRY=off C0083_TOP="$ZN_ROOT" pickman_signal_jail -- go test -v -count=1 -timeout 120s -overlay "$w/overlay.json" -run "$want" ./internal/watchmap) >"$w/out" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- '^--- PASS: TestAC5_PromotionByProjectAndSuiteAgreement' "$w/out" || grep -qE -- '--- (FAIL|SKIP):' "$w/out"; then
    cat "$w/out"
    rm -rf "$w"
    return 1
  fi
  rm -rf "$w"
}

promoted_unchanged() {
  local out changed
  out=$(git -C "$ZN_ROOT" diff --name-only origin/main...HEAD 2>&1) ||
    { echo "cannot compare with origin/main: $out"; return 1; }
  changed=$(printf '%s\n' "$out" | grep -E '^[^/]+/tests/acceptance/' | grep -Ev '^z-nile/tests/acceptance/c0083/' || true)
  [[ -z $changed ]] || { echo "promoted specs changed: $changed"; return 1; }
}

check "AC1: zn affected --suite harness|game|all|changed partitions projects in registry order, maps paths by location, honors --base, and exits 2 on bad values" run_go_ac '^TestAC1_AffectedSuiteSelection$' suites_test.go
check "AC2: z-nile/check.sh --suite narrows harness/game, runs --full --suite changed per touched suite with full static stages for root configs, keeps --suite all bare, and exits 2 on refusals" run_go_ac '^TestAC2_GateSuiteModesAndRefusals$' suites_test.go
check "AC3: zn watch-check refuses watch files that cross suites naming spec and path, and passes on the real tree" run_go_ac '^TestAC3_WatchCheckRefusesCrossings$' suites_test.go
check "AC4: on the real tree a game change selects zero tooling specs and a tooling/root change selects zero game specs" run_go_ac '^TestAC4_RealTreeSuiteIsolation$' suites_test.go
check "AC5: promotion routes by project home (never by item type) and watchmap.SuiteOf agrees with watchmap.ForSuite for every registered project" run_go_overlay_ac '^TestAC5_PromotionByProjectAndSuiteAgreement$'
check "AC6: zz-test documents suites, --suite, watch-check crossings and when both suites run, and zz-rules keeps Merging as bare --full" run_go_ac '^TestAC6_DocsSuitesAndMergeFull$' suites_test.go
check "AC7: no promoted spec changes outside c0083 (Overrides: none)" bash -c "$(declare -f promoted_unchanged); ZN_ROOT='$ZN_ROOT'; promoted_unchanged"

finish
