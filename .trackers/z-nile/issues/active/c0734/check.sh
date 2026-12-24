#!/usr/bin/env bash
# Acceptance checks for c0734. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0734 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0734"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local run_re=$1 log
  log=$(mktemp) || return 1
  trap 'rm -f "$log"' RETURN
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0734_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -run "$run_re" "$A/go_output_sweep_test.go") >"$log" 2>&1 || {
    tail -n 80 "$log"
    return 1
  }
  grep -qE -- "^--- PASS: ${run_re#^}" "$log" && ! grep -qE -- "^--- (FAIL|SKIP): " "$log" || {
    tail -n 80 "$log"
    return 1
  }
}

check "AC1: zn usage, version, unknown-command, and live outputs emit bare zn and zero ./zn" gotest '^TestC0734AC1_'
check "AC2: boundcmd defaults ZN to bare zn when ZN_CHECKOUT is unset while honoring explicit ZN_CHECKOUT" gotest '^TestC0734AC2_'
check "AC3: non-test Go string literals under z-nile/go/ emit zero unintended ./zn outside documented exclusions and keep z-work.md synced" gotest '^TestC0734AC3_'
check "AC4: c0733 dual-form guards and parsers remain intact for both bare zn and ./zn" gotest '^TestC0734AC4_'

finish
