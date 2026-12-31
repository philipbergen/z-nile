#!/usr/bin/env bash
# Acceptance checks for f0850. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to z-nile/tests/acceptance/f0850 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0850"

run_go_ac() {
  local want=$1 unfmt
  unfmt=$(gofmt -l "$A"/*.go) || return 1
  [[ -z $unfmt ]] || { echo "gofmt: $unfmt"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0850 acceptance must hold no .luau files"; return 1; }
  (cd go && F0850_GO_DIR="$ZN_ROOT/z-nile/go" F0850_APP_DIR="$ZN_ROOT/z-nile/app" pickman_signal_jail -- go test -v -count=1 -timeout 60s -run "$want" "$A/auto_exec_test.go")
}

check "AC1: binary replacement execs into the new binary with the same PID, drains SSE, preserves port and state, and advertises a new build" run_go_ac '^TestAC1_BinaryReplacementExecsSamePIDAndPort$'
check "AC2: dynamically enabled HTTP app survives exec on the same port without persisting owner tokens, lock stays held, and HTTP-off daemons stay HTTP-off" run_go_ac '^TestAC2_DynamicAppPreservedAndPoolDrained$'
check "AC3: replacing the binary with a non-executable file exits cleanly without hanging or leaking lock/state files (writes snapshot.json, removes <state>/http and the Unix socket file, releases <state>/lock)" run_go_ac '^TestAC3_NonExecutableReplacementExitsCleanly$'
check "AC4: live.js reloads once when a reconnected SSE hello event reports a different build, without elevating privileges or storing tokens" run_go_ac '^TestAC4_BrowserReloadsOnBuildChangeWithoutElevation$'

finish
