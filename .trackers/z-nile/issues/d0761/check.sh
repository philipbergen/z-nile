#!/usr/bin/env bash
# Acceptance checks for d0761. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0761 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0761"
FENCE="$PWD/lib/fence.sh"

run_ac_test() {
  local want=$1 use_jail=$2 log rc=0 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/d0761-ac.XXXXXX") || return 1
  if ! (
    cd "$PWD/go" &&
      export GOTELEMETRY=off D0761_TOP="$ZN_ROOT" &&
      if [[ $use_jail == jail ]]; then
        source "$FENCE" &&
          pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "$want" "$A/bind_env_test.go"
      else
        # AC2 spawns its own znlive serve --dir daemon; AC4 verifies query_test directly without pickman_signal_jail scrubbing.
        go test -count=1 -v -timeout 180s -run "$want" "$A/bind_env_test.go"
      fi
  ) >"$log" 2>&1; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  if ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rc=1
  fi
  rm -f "$log"
  return $rc
}

ac4() {
  run_ac_test '^TestD0761AC4_' direct || return 1
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l ./internal/testpool ./internal/cmd/query "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      export GOTELEMETRY=off &&
      go vet ./internal/testpool ./internal/cmd/query &&
      go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 -timeout 180s ./internal/testpool ./internal/cmd/query ./internal/cmd/check ./internal/cmd/done ./internal/modtest
  )
}

check "AC1: pickman_signal_jail scrubs ambient ZN_BIND_MEMBERS and ZN_BIND_EARLY across all execution paths while preserving explicit overrides and argv contracts" run_ac_test '^TestD0761AC1_' jail
check "AC2: sanitizeSignalEnv strips ambient ZN_BIND_MEMBERS and ZN_BIND_EARLY from KindSignal pool-exec workers while preserving TMPDIR, GOTMPDIR, and unrelated caller variables" run_ac_test '^TestD0761AC2_' direct
check "AC3: go_test_guarded in z-nile/check.sh scrubs ambient ZN_BIND_MEMBERS and ZN_BIND_EARLY before invoking pickman_signal_jail -- go test while preserving that literal contract" run_ac_test '^TestD0761AC3_' jail
check "AC4: execQueryQ isolates query tests so TestBasicQueryCommands passes under ambient ZN_BIND_MEMBERS and ZN_BIND_EARLY without pickman_signal_jail, and touched Go packages pass gofmt, go vet, sigguard, and go test -count=1" ac4

finish
