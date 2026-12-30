#!/usr/bin/env bash
# Acceptance checks for c0835. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/c0835 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0835"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local run_re=$1 log
  log=$(mktemp) || return 1
  trap 'rm -f "$log"' RETURN
  [[ -z $(gofmt -l "$A/narrowed_test.go") ]] || {
    echo "gofmt needed on $A/narrowed_test.go" >&2
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0835_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -run "$run_re" "$A/narrowed_test.go") >"$log" 2>&1 || {
    tail -n 80 "$log"
    return 1
  }
  local name="${run_re#^}"
  name="${name%\$}"
  grep -qE -- "^--- PASS: ${name} \(" "$log" && ! grep -qE -- "^--- (FAIL|SKIP): " "$log" || {
    tail -n 80 "$log"
    return 1
  }
}

check "AC1: c0522, c0523, and c0547 cmd-dispatch specs match their whole-file narrowed pins with zero undeclared promoted-spec or runtime edits" \
  gotest '^TestC0835AC1_NarrowedSpecsPinned$'
check "AC2: narrowed c0522, c0523, and c0547 cmd-dispatch specs pass under ZN_LUAU_SPECS=run lune run tests/run" \
  env ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0522/cmd-dispatch.spec.luau tests/acceptance/c0523/cmd-dispatch.spec.luau tests/acceptance/c0547/cmd-dispatch.spec.luau

finish
