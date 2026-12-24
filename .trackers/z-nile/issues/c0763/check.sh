#!/usr/bin/env bash
# Acceptance checks for c0763. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0763 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0763"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local run_re=$1 log
  log=$(mktemp) || return 1
  trap 'rm -f "$log"' RETURN
  [[ -z $(gofmt -l "$A/c0547_specs_test.go") ]] || {
    echo "gofmt needed on $A/c0547_specs_test.go" >&2
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0763_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -run "$run_re" "$A/c0547_specs_test.go") >"$log" 2>&1 || {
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

check "AC1: parity-cmds.spec.luau c0010.md fixture includes Steelman Simpler and keeps trace.md line refs aligned" \
  gotest '^TestC0763AC1_ParityCmdsFixture$'
check "AC2: cmd-dispatch.spec.luau isolates bareRepo via ZN_LAUNCHER_TOP, aligns stack as guarded, adds Steelman Simpler to c0010.md, and passes under ancestor .trackers/" \
  gotest '^TestC0763AC2_CmdDispatchFixture$'
check "AC3: parity-cmds.spec.luau and cmd-dispatch.spec.luau pass under ZN_LUAU_SPECS=run lune run tests/run" \
  env ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0547/parity-cmds.spec.luau tests/acceptance/c0547/cmd-dispatch.spec.luau

finish
