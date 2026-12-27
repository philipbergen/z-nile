#!/usr/bin/env bash
# Acceptance checks for c0811. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0811 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0811"

run_go_ac() {
  local test_name="$1"
  test -z "$(gofmt -l "$A")" || return 1
  "$ZN_ROOT/zn" roots >/dev/null || return 1
  local zn_bin="$ZN_ROOT/.cache/bin/zn"
  test -x "$zn_bin" || return 1
  (
    source "$PWD/lib/goenv.sh"
    GOCACHE=$(go_shared_cache "$PWD/.cache/go-build") || exit 1
    export GOCACHE
    ZN_TEST_BIN="$zn_bin" pickman_signal_jail -- go test -v -count=1 -run "^${test_name}$" "$A/c0811_test.go"
  )
}

run_ac3() {
  run_go_ac TestAC3_StopLeavesDraftPRsOpen || return 1
  (
    source "$PWD/lib/goenv.sh"
    GOCACHE=$(go_shared_cache "$PWD/.cache/go-build") || exit 1
    export GOCACHE
    cd "$PWD/go" || exit 1
    test -z "$(gofmt -l internal/cmd/deliveryutil internal/cmd/done internal/cmd/closecmd)" || exit 1
    go vet ./internal/cmd/deliveryutil ./internal/cmd/done ./internal/cmd/closecmd || exit 1
    go run ./cmd/sigguard . || exit 1
    pickman_signal_jail -- go test -count=1 ./internal/cmd/deliveryutil ./internal/cmd/done ./internal/cmd/closecmd
  )
}

check "AC1: zn done closes landed and superseded draft PRs only, without deleting branches, and warns on gh failure" run_go_ac TestAC1_DoneClosesDraftPRs
check "AC2: zn close closes matching draft PRs (skipping rafts with open members and non-drafts), skips --carry, and warns on gh failure" run_go_ac TestAC2_CloseClosesDraftPRs
check "AC3: zn stop leaves draft PRs open and touched Go packages pass hygiene and unit tests" run_ac3

finish
