#!/usr/bin/env bash
# Acceptance checks for c0812. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0812 after it
A="$HERE/acceptance"
SEQ=0
if [[ -d $A ]]; then
  SEQ=1
else
  A="$PWD/tests/acceptance/c0812"
fi
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0812 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/c0812-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module c0812accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/grandplan_guards_test.go" "$w/grandplan_guards_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0812-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      C0812_REPO_ROOT="$ZN_ROOT" C0812_SEQUESTERED="$SEQ" GOTELEMETRY=off GOTOOLCHAIN=local \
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

check "AC1: f0630 AC4, f0703 AC3/AC5, and f0712 AC2 pass on Grand Plan without svg.gv-edges or .gv-portal, and f0712 AC2 fails closed when no jump link exists" \
  run_go_ac '^TestAC1_GrandPlanWithoutSvgEdgesOrPortals$'
check "AC2: done/f0630/check.sh refreshes only G= to match the masked digest, keeps C= unchanged, and no undeclared production or harness file changes" \
  run_go_ac '^TestAC2_DigestAndBlastRadius$'
check "AC3: f0630, f0703, f0712, and c0705 promoted suites all pass on unchanged z-nile/app" \
  run_suites

finish