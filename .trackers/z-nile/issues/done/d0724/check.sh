#!/usr/bin/env bash
# Acceptance checks for d0724. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0724 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0724"
FENCE="$PWD/lib/fence.sh"
TOP="$(cd "$PWD/.." && pwd -P)"

run_ac_test() {
  local name="$1"
  local bin="" log
  log=$(mktemp "${TMPDIR:-/tmp}/d0724-log.XXXXXX") || return 1
  if [[ $name == TestD0724AC3_HotZnliveWireContractAndBusSync ]]; then
    bin=$(mktemp "${TMPDIR:-/tmp}/d0724-znlive.XXXXXX") || { rm -f "$log"; return 1; }
    if ! (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go build -o "$bin" ./cmd/znlive) >"$log" 2>&1; then
      tail -n 60 "$log"
      rm -f "$bin" "$log"
      return 1
    fi
  fi
  local unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  if ! (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off D0724_REPO_TOP="$TOP" D0724_ZNLIVE_BIN="$bin" pickman_signal_jail -- go test -count=1 -v -timeout 360s -run "^${name}$" "$A/d0724_test.go") >"$log" 2>&1; then
    tail -n 80 "$log"
    [[ -n $bin ]] && rm -f "$bin"
    rm -f "$log"
    return 1
  fi
  if ! grep -qE -- "^--- PASS: ${name} \(" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    [[ -n $bin ]] && rm -f "$bin"
    rm -f "$log"
    return 1
  fi
  [[ -n $bin ]] && rm -f "$bin"
  rm -f "$log"
}

run_ac2() {
  local w log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  w="$PWD/.cache/d0724-go-$$"
  rm -rf "$w"
  mkdir -p "$w" && cp -R go/. "$w/" && mkdir -p "$w/internal/d0724accept" && cp "$A/broker_validate_test.go" "$w/internal/d0724accept/broker_validate_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/d0724-ac2.XXXXXX") || { rm -rf "$w"; return 1; }
  (source "$FENCE" && cd "$w" && GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -v -timeout 120s -run '^TestD0724AC2_BrokerPushRefAndStateBusValidation$' ./internal/d0724accept) >"$log" 2>&1
  rc=$?
  rm -rf "$w"
  if ((rc != 0)) || ! grep -qE -- '^--- PASS: TestD0724AC2_BrokerPushRefAndStateBusValidation \(' "$log" || grep -qE -- '--- (FAIL|SKIP): ' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac4() {
  (
    source "$FENCE" && cd "$PWD/go" && export GOTELEMETRY=off &&
      test -z "$(gofmt -l ./internal/publish ./internal/statebus)" &&
      go vet ./internal/publish ./internal/statebus &&
      go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 ./internal/publish ./internal/statebus ./internal/proofcache ./internal/modtest &&
      pickman_signal_jail -- go test -count=1 -run '^(TestCachePaths|TestRepoFence|TestArchitecture|TestScanningLoops|TestSpecIsolation)$' ./internal/znguards/repoguards
  )
}

check "AC1: check.sh --plan writes nothing across missing/stale zn, flag order, and ZN_MEASURED=1, validates ZN_SCRATCH_DIR fail-closed, and --static routes scratch dirs" run_ac_test TestD0724AC1_CheckPlanWriteNothingAndScratchValidation
check "AC2: publish.BrokerPushRef and statebus.ValidateCommit reject invalid refs, non-fast-forwards, and malformed TSV payloads" run_ac2
check "AC3: znlive hot index RPCs return warm hits, /api/{units,themes,approvals,state} serve valid schemas, bus sync stays off main, and named --dir stays isolated" run_ac_test TestD0724AC3_HotZnliveWireContractAndBusSync
check "AC4: touched Go packages and affected guard suites pass gofmt, go vet, cmd/sigguard, and go test -count=1" ac4

finish
