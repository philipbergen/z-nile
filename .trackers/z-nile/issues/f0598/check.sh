#!/usr/bin/env bash
# Acceptance checks for f0598. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0598 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0598"
FENCE="$PWD/lib/fence.sh"

# gotest <ac> <args...>: run matching TestF0598AC<ac>_ cases in the signal jail, requiring >=1 PASS and zero FAIL/SKIP.
gotest() {
  local n=$1 log rc
  shift
  log=$(mktemp "${TMPDIR:-/tmp}/f0598-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0598_GO_DIR="$PWD" F0598_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 180s "$@") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestF0598AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac6() {
  gotest 6 -run "^TestF0598AC6_" "$A/wait_test.go" || return 1
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -race -count=1 ./internal/cmd/approve && pickman_signal_jail -- go test -count=1 ./cmd/zn ./internal/boundcmd ./internal/modtest && pickman_signal_jail -- go test -count=1 -run '^TestPortGolden/approve/' ./internal/porttest) || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0692_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -run '^TestC0692AC1_' "$PWD/../tests/acceptance/c0692/docs_test.go") || return 1
  ZN_LUAU_SPECS=run lune run tests/run -- \
    tests/acceptance/c0476/agents-md.spec.luau \
    tests/acceptance/c0560/docs.spec.luau \
    tests/acceptance/c0560/hook.spec.luau \
    tests/acceptance/c0560/poll-fixture.spec.luau \
    tests/acceptance/c0585/docs.spec.luau \
    tests/acceptance/c0585/monitor.spec.luau
}

check "AC1: CLI validation, bounded arguments, and ZN_DISPATCH=1 refusal" gotest 1 -run "^TestF0598AC1_" "$A/wait_test.go"
check "AC2: exit codes 0, 3, 124, already-expired deadline, and SIGTERM" gotest 2 -run "^TestF0598AC2_" "$A/wait_test.go"
check "AC3: local file and git-ref watch exits 0 within 1 second" gotest 3 -run "^TestF0598AC3_" "$A/wait_test.go"
check "AC4: 60-second remote git fetch fallback and main-only sync" gotest 4 -run "^TestF0598AC4_" "$A/wait_test.go"
check "AC5: boundcmd allows --wait and keeps recording forms refused" gotest 5 -run "^TestF0598AC5_" "$A/wait_test.go"
check "AC6: docs updated and hygiene/regression checks pass" ac6

finish
