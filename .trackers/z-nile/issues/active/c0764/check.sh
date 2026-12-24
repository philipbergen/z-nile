#!/usr/bin/env bash
# Acceptance checks for c0764. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0764 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0764"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local run_re=$1 name log rc
  name="${run_re#^}"
  name="${name%\$}"
  [[ -z $(gofmt -l "$A/callers_allowlist_test.go") ]] || {
    echo "gofmt needed on $A/callers_allowlist_test.go" >&2
    return 1
  }
  log=$(mktemp "${TMPDIR:-/tmp}/c0764-log.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0764_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -run "$run_re" "$A/callers_allowlist_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name} \(" "$log" || grep -qE -- "^--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check_callers_spec() {
  stylua --check "$PWD/tests/acceptance/c0194/callers.spec.luau" &&
    selene --quiet "$PWD/tests/acceptance/c0194/callers.spec.luau" &&
    env ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0194/callers.spec.luau
}

check "AC1: ALLOWED[z-nile/check.sh] in c0194/callers.spec.luau allows zn-plan.XXXXXX mktemp while preserving existing entries and adding no others" \
  gotest '^TestC0764AC1_AllowZnPlanMktemp$'
check "AC2: c0194/callers.spec.luau passes stylua --check, selene --quiet, and ZN_LUAU_SPECS=run lune run tests/run" \
  check_callers_spec

finish
