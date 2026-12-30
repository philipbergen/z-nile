#!/usr/bin/env bash
# Acceptance checks for d0847. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/d0847 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0847"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

blackbox() {
  local n=$1 log rc unfmt cache
  unfmt=$(gofmt -l "$A/d0847_test.go") || return 1
  if [[ -n $unfmt ]]; then
    echo "FAIL: gofmt needed: $unfmt"
    return 1
  fi
  if [[ -n $(find "$A" -name '*.luau') ]]; then
    echo "FAIL: d0847 acceptance must hold no .luau files"
    return 1
  fi
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache" || return 1
  log=$(mktemp "$PWD/.cache/d0847-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOCACHE="$cache" GOTELEMETRY=off GOTOOLCHAIN=local D0847_TOP="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "^TestD0847AC${n}_" "$A/d0847_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestD0847AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac4() {
  local cache
  cache=$(go_cache) || return 1
  (
    source "$FENCE" && cd "$PWD/go" && export GOCACHE="$cache" GOTELEMETRY=off GOTOOLCHAIN=local &&
      test -z "$(gofmt -l ./internal/where ./internal/livecmd)" &&
      go vet ./internal/where ./internal/livecmd &&
      go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 ./internal/where ./internal/livecmd ./internal/modtest &&
      D0762_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -run "^TestD0762AC1_" "$ZN_ROOT/z-nile/tests/acceptance/d0762/pool_dir_test.go" &&
      pickman_signal_jail -- go test -count=1 -run "^TestAC1_SharedAgentEnvTTYQuestionsAndGoHygiene$" "$ZN_ROOT/z-nile/tests/acceptance/f0482/agentenv_tty_test.go"
  )
}

check "AC1: where.IsDefaultDir resolves <repo>/.cache/live past a .cache/.git fence sentinel while MainCheckout still returns ErrNoRepo" blackbox 1
check "AC2: znlive serve started from / with ZN_LIVE_ROOT stripped recognizes <repo>/.cache/live past .cache/.git so zn app --owner succeeds with #t=<64-hex>" blackbox 2
check "AC3: zn app --owner checks caller CWD canonical checkout before starting a daemon and empty-canonicalRepo daemon refuses clearly naming zn live shutdown" blackbox 3
check "AC4: Go hygiene, where/livecmd/modtest suites, and fence/f0482 regression tests stay green" ac4

finish
