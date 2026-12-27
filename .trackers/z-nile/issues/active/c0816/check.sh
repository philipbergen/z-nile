#!/usr/bin/env bash
# Acceptance checks for c0816. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0816 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0816"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w go_dir
  name="${want#^}"
  name="${name%\$}"
  go_dir="$PWD/go"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0816 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/c0816-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module c0816accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/dynamic_workers_test.go" "$w/dynamic_workers_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0816-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      C0816_GO_DIR="$go_dir" GOTELEMETRY=off GOTOOLCHAIN=local \
        pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "$want" .
  ) >"$log" 2>&1
  rc=$?
  rm -rf "$w"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |\$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 100 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

run_existing_go_tests() {
  local unformatted
  unformatted=$(gofmt -l "$PWD/go/internal/testpool" "$PWD/go/internal/livecmd" "$PWD/go/internal/where") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      GOTELEMETRY=off GOTOOLCHAIN=local \
        pickman_signal_jail -- go vet ./internal/testpool ./internal/livecmd ./internal/where &&
      GOTELEMETRY=off GOTOOLCHAIN=local \
        pickman_signal_jail -- go test -count=1 -timeout 180s ./internal/testpool ./internal/livecmd ./internal/where
  )
}

check "AC1: testpool derives default MaxWorkers from runtime.NumCPU(), removes MaxWorkersLimit clamping, honors ZN_POOL_MAX_WORKERS when unset in Config, and rejects invalid ZN_POOL_MAX_WORKERS" \
  run_go_ac '^TestAC1_TestpoolDynamicDefaultAndOverride$'
check "AC2: znlive serve defaults max_workers to runtime.NumCPU(), honors --max-workers and ZN_POOL_MAX_WORKERS (flag wins), rejects invalid or conflicting flags with exit 2, rejects --max-workers on non-serve commands, and keeps --pool-max working" \
  run_go_ac '^TestAC2_ZnliveServeMaxWorkersAndEnv$'
check "AC3: where.DaemonEnv forwards ZN_POOL_MAX_WORKERS, testpool.SanitizeSpecEnv strips it, and no MaxWorkersLimit remains in testpool source" \
  run_go_ac '^TestAC3_DaemonEnvAndNoHardCap$'
check "AC4: existing testpool, livecmd, and where Go test suites pass with go vet and gofmt clean" \
  run_existing_go_tests

finish
