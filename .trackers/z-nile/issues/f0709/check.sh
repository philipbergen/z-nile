#!/usr/bin/env bash
# Acceptance checks for f0709. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0709 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0709"
FENCE="$PWD/lib/fence.sh"

# gotest <ac> <args...>: run matching TestF0709AC<ac>_ cases in the signal jail, requiring >=1 PASS and zero FAIL/SKIP.
gotest() {
  local n=$1 log rc
  shift
  log=$(mktemp "${TMPDIR:-/tmp}/f0709-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0709_GO_DIR="$PWD" pickman_signal_jail -- go test -count=1 -v -timeout 600s "$@") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestF0709AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac6() {
  gotest 6 -run "^TestF0709AC6_" "$A/batch_test.go" || return 1
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -race -count=1 ./internal/cmd/approve && pickman_signal_jail -- go test -count=1 ./internal/modtest ./internal/publish && pickman_signal_jail -- go test -count=1 -run '^TestPort' ./internal/porttest) || return 1
  ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0283/publish.spec.luau
}

check "AC1: multi-ID guards run once, non-issue IDs fail fast, IDs dedupe in order, and origin fetches run once" gotest 1 -run "^TestF0709AC1_" "$A/batch_test.go"
check "AC2: origin/main batch validates in parallel, commits atomically with 9+ ID body format, and fast-forwards once" gotest 2 -run "^TestF0709AC2_" "$A/batch_test.go"
check "AC3: partial failures approve valid tickets with exit 1, and failed/offline publish writes per-ticket pending refs for batched --publish" gotest 3 -run "^TestF0709AC3_" "$A/batch_test.go"
check "AC4: origin/<layer> and local worktree destinations each batch into one commit and one push, with no pending-approve fallback on origin/<layer>" gotest 4 -run "^TestF0709AC4_" "$A/batch_test.go"
check "AC5: parallel --check prints results in deterministic input order and --check/--publish work in any flag position" gotest 5 -run "^TestF0709AC5_" "$A/batch_test.go"
check "AC6: single-ID behavior unchanged, race-free approve tests, c0594 goldens, c0283 publish pin, gofmt, go vet, sigguard, and modtest pass" ac6

finish
