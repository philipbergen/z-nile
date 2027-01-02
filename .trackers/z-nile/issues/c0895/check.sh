#!/usr/bin/env bash
# Acceptance checks for c0895. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `zn done`, promoted to z-nile/tests/acceptance/c0895 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0895"
FENCE="$PWD/lib/fence.sh"
F0619="$PWD/tests/acceptance/f0619"

accept() {
  local t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0895-gotest.XXXXXX") || return 1
  (source "$FENCE" && ZN_ROOT="$(dirname "$PWD")" && export ZN_ROOT && cd go && TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s -v "$@") || rc=$?
  rm -rf "$t"
  return $rc
}

f0619_baseline() {
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "c0895's acceptance folder holds a .luau file: z-nile work is Go only" >&2
    return 1
  }
  [[ -z $(gofmt -l "$F0619/fixture_test.go") ]] || {
    echo "gofmt -l is not empty for z-nile/tests/acceptance/f0619/fixture_test.go" >&2
    return 1
  }
  local work rc=0
  mkdir -p "$PWD/.cache"
  work=$(mktemp -d "$PWD/.cache/c0895-f0619.XXXXXX") || return 1
  (
    cp -R "$PWD/go" "$work/go" &&
      mkdir -p "$work/go/internal/f0619accept" &&
      cp "$F0619"/*_test.go "$work/go/internal/f0619accept/" &&
      go -C "$work/go" build -buildvcs=false -o "$work/znlive" ./cmd/znlive &&
      source "$FENCE" &&
      ZN_ROOT="$(dirname "$PWD")" &&
      export ZN_ROOT F0619_ZNLIVE="$work/znlive" &&
      cd "$work/go" &&
      TMPDIR="$work" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s -v -run '^(TestAC1ThreeConcurrentRaftsLandAsChainedBinds|TestAC3SlotsVerifyInParallelOnSpeculativeTrees)$' ./internal/f0619accept
  ) || rc=$?
  rm -rf "$work"
  return $rc
}

check "AC1: f0619/fixture_test.go::startDaemon defaults ZN_HEAVY_TEST_SLOTS=4 before applying caller env overrides" \
  accept "$A/narrow_test.go" -run '^TestC0895AC1StartDaemonSetsHeavyTestSlotsWithOverride$'
check "AC2: f0619/fixture_test.go passes gofmt -l, acceptance/ holds no Luau specs, and f0619 parallel-verification tests (AC1, AC3) stay green on the current checkout" \
  f0619_baseline

finish
