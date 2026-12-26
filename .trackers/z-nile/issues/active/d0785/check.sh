#!/usr/bin/env bash
# Acceptance checks for d0785. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0785 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0785"
FENCE="$PWD/lib/fence.sh"

run_ac_test() {
  local name=$1 log rc=0 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/d0785-ac.XXXXXX") || return 1
  if ! (
    source "$FENCE" &&
      cd "$PWD/go" &&
      export GOTELEMETRY=off D0785_REPO_TOP="$ZN_ROOT" &&
      pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "^${name}$" "$A/d0785_test.go"
  ) >"$log" 2>&1; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  if ! grep -qE -- "^--- PASS: ${name} \(" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rc=1
  fi
  rm -f "$log"
  return $rc
}

ac3() {
  bash -n "$PWD/check.sh" || return 1
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      export GOTELEMETRY=off &&
      pickman_signal_jail -- go test -count=1 -timeout 180s ./internal/proofcache
  )
}

check "AC1: z-nile/check.sh parses go_sel with pipe-backed process substitution, guards empty go_test_pkgs, and preserves --affected --plan output under /bin/bash" run_ac_test TestD0785AC1_GoAffectedPlanUsesProcessSubstitution
check "AC2: z-nile/check.sh has no remaining Bash here-strings and preserves pipe-delimited pending_cache_records field parsing and bash -n syntax" run_ac_test TestD0785AC2_NoHereStringsAndRecordReadParity
check "AC3: z-nile/check.sh passes bash -n and internal/proofcache passes go test -count=1 under pickman_signal_jail" ac3

finish
