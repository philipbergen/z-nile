#!/usr/bin/env bash
# Acceptance checks for c0831. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/c0831 after it
A="$HERE/acceptance"
SEQ=0
if [[ -d $A ]]; then
  SEQ=1
else
  A="$PWD/tests/acceptance/c0831"
fi
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0831 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/c0831-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module c0831accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/surfaces_narrow_test.go" "$w/surfaces_narrow_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0831-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      C0831_REPO_ROOT="$ZN_ROOT" C0831_SEQUESTERED="$SEQ" GOTELEMETRY=off GOTOOLCHAIN=local \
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

run_suites() {
  ZN_APP_DIR="$PWD/app" node --test "$PWD/tests/acceptance/f0578/surfaces.test.mjs" || return $?
  node "$PWD/tests/tooling/app-surfaces.node.js" "$PWD/app" "$ZN_ROOT"
}

check "AC1: z-nile/tests/acceptance/f0578/surfaces.test.mjs AC2 skips deleted kit helpers (t === \"undefined\") when god.stats, money, and prng are removed, and still fails closed when KIT holds unfrozen non-function state" \
  run_go_ac '^TestAC1_SkipsDeletedKitHelpersAndKeepsStateGuard$'
check "AC2: .trackers/z-nile/issues/done/f0578/check.sh refreshes only S= to match the masked SHA-256 digest of surfaces.test.mjs, page-harness.mjs, and facts.mjs while keeping L= and G= unchanged and leaving z-nile/app/ and z-nile/go/ untouched" \
  run_go_ac '^TestAC2_DoneF0578DigestAndScope$'
check "AC3: z-nile/tests/acceptance/f0578/surfaces.test.mjs and z-nile/tests/tooling/app-surfaces.node.js pass on z-nile/app" \
  run_suites

finish
