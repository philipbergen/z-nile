#!/usr/bin/env bash
# Acceptance checks for d0751. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0751 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0751"
FENCE="$PWD/lib/fence.sh"

_D0751_BUILD_DIR=""
_D0751_BUILD_RC=0
_D0751_BUILD_LOG=""
trap '[[ -z $_D0751_BUILD_DIR ]] || rm -rf "$_D0751_BUILD_DIR"' EXIT

if [[ -z ${AC_LIST:-} ]]; then
  _D0751_BUILD_DIR=$(mktemp -d "${TMPDIR:-/tmp}/d0751-zn.XXXXXX") || {
    _D0751_BUILD_RC=1
  }
  if ((_D0751_BUILD_RC == 0)); then
    export D0751_ZN_BIN="$_D0751_BUILD_DIR/zn"
    _D0751_BUILD_LOG="$_D0751_BUILD_DIR/build.log"
    (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go build -o "$D0751_ZN_BIN" ./cmd/zn) >"$_D0751_BUILD_LOG" 2>&1
    _D0751_BUILD_RC=$?
  fi
fi

run_ac_test() {
  local want="$1" log rc=0 unformatted
  if ((_D0751_BUILD_RC != 0)); then
    [[ -n $_D0751_BUILD_LOG && -f $_D0751_BUILD_LOG ]] && tail -n 80 "$_D0751_BUILD_LOG"
    echo "go build ./cmd/zn failed (rc=$_D0751_BUILD_RC)"
    return 1
  fi
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/d0751-ac.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off D0751_ZN_BIN="$D0751_ZN_BIN" pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "$want" "$A/start_no_track_test.go") >"$log" 2>&1
  rc=$?
  local name="${want#^}"
  name="${name%\$}"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name} \(" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac3() {
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l ./internal/cmd/start "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      export GOTELEMETRY=off &&
      go vet ./internal/cmd/start &&
      go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 -timeout 120s ./internal/cmd/start ./internal/modtest
  )
}

check "AC1: startReadiedRaft passes --no-track on git switch -c so switch leaves .git/config unchanged and sets no upstream tracking to origin/main" run_ac_test '^TestD0751AC1_StartReadiedNoTrack$'
check "AC2: startBacklogRaft passes --no-track on git switch -c so switch leaves .git/config unchanged and sets no upstream tracking to origin/main" run_ac_test '^TestD0751AC2_StartBacklogNoTrack$'
check "AC3: touched start Go package passes gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest" ac3

finish
