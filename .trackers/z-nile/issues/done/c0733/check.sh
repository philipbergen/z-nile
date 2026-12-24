#!/usr/bin/env bash
# Acceptance checks for c0733. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0733 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0733"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local run_re=$1 log
  log=$(mktemp) || return 1
  trap 'rm -f "$log"' RETURN
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0733_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -run "$run_re" "$A/install_doctor_parsers_test.go") >"$log" 2>&1 || {
    tail -n 80 "$log"
    return 1
  }
  grep -qE -- "^--- PASS: ${run_re#^}" "$log" && ! grep -qE -- "^--- (FAIL|SKIP): " "$log" || {
    tail -n 80 "$log"
    return 1
  }
}

check "AC1: SETUP.md documents ./zn install in the host setup flow" gotest '^TestC0733AC1_'
check "AC2: z-nile/setup.sh runs ./zn install before doctor and gate, and skips it for --tools and --doctor" gotest '^TestC0733AC2_'
check "AC3: zn doctor fails when zn is missing, unstamped, or out of date on PATH, and passes when current or without origin/main" gotest '^TestC0733AC3_'
check "AC4: checkdesign, workpick, boundcmd, and guardbash accept both bare zn and ./zn without loosening any guard" gotest '^TestC0733AC4_'

finish
