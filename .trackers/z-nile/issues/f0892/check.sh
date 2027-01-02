#!/usr/bin/env bash
# Acceptance checks for f0892. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to z-nile/tests/acceptance/f0892 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0892"
GO="$ZN_ROOT/z-nile/go"
WORK="$ZN_ROOT/.cache/f0892/check-$$"
trap 'rm -rf "$WORK"' EXIT

prepare_bins() {
  [[ -x $WORK/zn && -x $WORK/znlive ]] && return 0
  mkdir -p "$WORK" &&
    go -C "$GO" build -buildvcs=false -o "$WORK/zn" ./cmd/zn &&
    go -C "$GO" build -buildvcs=false -o "$WORK/znlive" ./cmd/znlive
}

run_go_ac() {
  local want=$1 unfmt
  unfmt=$(gofmt -l "$A"/*.go) || return 1
  [[ -z $unfmt ]] || { echo "gofmt: $unfmt"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0892 acceptance must hold no .luau files"; return 1; }
  prepare_bins || return 1
  (cd go && F0892_GO_DIR="$GO" F0892_ZN="$WORK/zn" F0892_ZNLIVE="$WORK/znlive" pickman_signal_jail -- go test -v -count=1 -timeout 120s -run "$want" "$A/semaphore_test.go")
}

hygiene() {
  [[ -z "$(gofmt -l "$GO")" ]] || { gofmt -l "$GO"; return 1; }
  (cd go && go vet ./...) || return 1
  (cd go && go run ./cmd/sigguard .) || return 1
  local pkg outside
  for pkg in ./internal/testsem ./internal/mergetrain; do
    outside="$(cd go && go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' "$pkg")" || return 1
    outside="$(grep -v '^$' <<<"$outside" || true)"
    ! grep -q '^znile/internal/cmd/' <<<"$outside" || { echo "$pkg imports a command package"; return 1; }
    ! grep -qv '^znile/' <<<"$outside" || { echo "$pkg imports outside stdlib: $outside"; return 1; }
  done
  (cd go && pickman_signal_jail -- go test -count=1 -timeout 180s ./internal/testsem ./internal/mergetrain ./internal/livecmd ./internal/where ./internal/testpool ./internal/cmd/done ./internal/cmd/finish ./internal/gittest ./internal/modtest) || return 1
}

check "AC1: default merge-train serializes concurrent slots, emits waiting status in stream and zn done, and promotes next slot after verified-ok" run_go_ac '^TestAC1_MergeTrainSerializesVerifyAndEmitsWaiting$'
check "AC2: ZN_HEAVY_TEST_SLOTS and --train-max-verifying configure positive integer concurrency and refuse invalid values" run_go_ac '^TestAC2_ConfigurableConcurrencyLimitAndValidation$'
check "AC3: machine-wide semaphore coordinates zn finish and direct zn done with holder records and waiting lines while leaving static ungated" run_go_ac '^TestAC3_MachineWideCoordinationFinishAndDirectDone$'
check "AC4: dead-holder and reused-PID slots are reclaimed while live matching holders stay protected" run_go_ac '^TestAC4_DeadHolderAndReusedPIDReclamation$'
check "AC5: Go hygiene passes (gofmt, vet, sigguard, package boundaries, touched package including gittest, testpool, where, and modtest tests)" hygiene

finish
