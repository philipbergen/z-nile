#!/usr/bin/env bash
# Acceptance checks for d0719. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0719 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0719"
FENCE="$PWD/lib/fence.sh"

WORK=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

copy() {
  [[ -n $WORK && -d $WORK/go ]] && return 0
  mkdir -p "$PWD/.cache" || return 1
  WORK=$(mktemp -d "$PWD/.cache/d0719-go.XXXXXX") || return 1
  cp -R "$PWD/go" "$WORK/go" || return 1
  cp "$A/ac1_reprep_test.go" "$WORK/go/internal/trackerstate/d0719_ac1_reprep_test.go" || return 1
  cp "$A/ac2_raft_test.go" "$WORK/go/internal/trackerstate/d0719_ac2_raft_test.go" || return 1
  cp "$A/ac3_dispatch_test.go" "$WORK/go/internal/cmd/dispatch/d0719_ac3_dispatch_test.go" || return 1
}

gotest() {
  local log=$1 dir=$2
  shift 2
  (source "$FENCE" && cd "$dir" && GOTELEMETRY=off pickman_signal_jail -- go test "$@") >"$log" 2>&1 || {
    tail -n 80 "$log"
    return 1
  }
}

probes() {
  local n=$1 pkg=$2 log
  copy || return 1
  log="$WORK/ac$n-${pkg//\//_}.log"
  gotest "$log" "$WORK/go" -count=1 -v -timeout 600s -run "^TestD0719AC${n}_" "./$pkg" || return 1
  grep -q -- "--- PASS: TestD0719AC${n}_" "$log" && ! grep -qE -- "--- (FAIL|SKIP): " "$log" || {
    tail -n 80 "$log"
    return 1
  }
}

hygiene() {
  [[ -z "$(gofmt -l "$PWD/go")" ]] || { gofmt -l "$PWD/go"; return 1; }
  go -C "$PWD/go" vet ./... || return 1
  go -C "$PWD/go" run ./cmd/sigguard . || return 1
  local hwork log rc
  mkdir -p "$PWD/.cache" || return 1
  hwork=$(mktemp -d "$PWD/.cache/d0719-hygiene.XXXXXX") || return 1
  log="$hwork/hygiene.log"
  gotest "$log" "$PWD/go" -count=1 -timeout 600s ./internal/trackerstate ./internal/cmd/dispatch
  rc=$?
  rm -rf -- "${hwork:?}"
  return $rc
}

check "AC1: IsValidStagedPrep accepts draft-to-ready and non-closed staged preps/re-preps while IsValidDraftToReadyPrep stays draft-only" probes 1 internal/trackerstate
check "AC2: IsValidStagedRaft accepts valid staged raft landings matching broker rules and rejects forged variants" probes 2 internal/trackerstate
check "AC3: vetMainResult accepts other items' re-preps and staged rafts, refuses own target, and tripwire stops masking legitimate fast-forwards past paused commits" probes 3 internal/cmd/dispatch
check "AC4: Go hygiene passes (gofmt, vet, sigguard, and trackerstate/cmd/dispatch suites)" hygiene

finish
