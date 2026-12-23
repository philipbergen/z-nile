#!/usr/bin/env bash
# Acceptance checks for d0454. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0454 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0454"
FENCE="$PWD/lib/fence.sh"

# gotest <ac> <args...>: run matching TestD0454AC<ac>_ cases in the signal jail, requiring >=1 PASS and zero FAIL/SKIP.
gotest() {
  local n=$1 log rc
  shift
  log=$(mktemp "${TMPDIR:-/tmp}/d0454-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -v -timeout 300s "$@") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestD0454AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac7() {
  local pkgs=(./internal/cmd/deliveryutil ./internal/cmd/approve ./internal/cmd/restack ./internal/cmd/commit ./internal/modtest)
  local unfmt
  (
    source "$FENCE" && cd "$PWD/go" && export GOTELEMETRY=off ZN_TEST_POOL=off &&
      unfmt="$(gofmt -l "${pkgs[@]}" "$A/layer_push_test.go")" &&
      { [[ -z $unfmt ]] || { echo "gofmt: $unfmt"; return 1; }; } &&
      go vet "${pkgs[@]}" &&
      pickman_signal_jail -- go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 "${pkgs[@]}"
  )
}

check "AC1: ./zn commit writes refs/zn/pushed/<layer> after exit 0 and leaves it unchanged on push failure" gotest 1 -run "^TestD0454AC1_" "$A/layer_push_test.go"
check "AC2: ./zn approve writes refs/zn/pushed/<layer> on single and batch layer push paths after exit 0 and leaves it unchanged on failure" gotest 2 -run "^TestD0454AC2_" "$A/layer_push_test.go"
check "AC3: ./zn start, finish, and restack write refs/zn/pushed/<layer> after exit 0 and leave it unchanged on failure" gotest 3 -run "^TestD0454AC3_" "$A/layer_push_test.go"
check "AC4: After a ./zn commit push, restack does not refuse the layer as someone else's work across conflict+--continue, red check, exit 75, kill before push, and hand amend" gotest 4 -run "^TestD0454AC4_" "$A/layer_push_test.go"
check "AC5: After a ./zn approve push, restack does not refuse the layer as someone else's work across hand amend and conflict+--continue" gotest 5 -run "^TestD0454AC5_" "$A/layer_push_test.go"
check "AC6: Restack keeps refusing diverged layers whose origin tip != refs/zn/pushed/<layer> and keeps taking origin's tip when local has no extra commits" gotest 6 -run "^TestD0454AC6_" "$A/layer_push_test.go"
check "AC7: gofmt, go vet, sigguard, and go test pass on touched Go packages and acceptance test" ac7

finish
