#!/usr/bin/env bash
# Acceptance checks for f0670. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/f0670 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0670"
FENCE="$PWD/lib/fence.sh"

# blackbox <n> <file>: run AC n's single Go acceptance test inside the signal jail; must pass and never skip.
blackbox() {
  local n=$1 file=$2 log rc
  mkdir -p "$PWD/.cache" || return 1
  log=$(mktemp "$PWD/.cache/f0670-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0670_TOP="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "^TestF0670AC${n}_" "$A/$file") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestF0670AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

# AC1: gobudget judges uncached go test -count=1 ./... all green within 140 s on this 18-core Mac (2026-12-26 Scope decision Bucket A #8; unit-test VCS fake split into f0777).
verdict() {
  source "$FENCE" || return 1
  local g="$PWD/go" out rc report="$ZN_ROOT/.cache/f0670-gobudget.txt"
  out=$(cd "$g" && GOTELEMETRY=off pickman_signal_jail -- go run ./cmd/gobudget --budget 140s 2>&1)
  rc=$?
  printf '%s\n' "$out"
  rm -rf "$report"
  if [[ -e $report || -L $report ]]; then
    echo "FAIL: could not clear $report"
    return 1
  fi
  if ! (set -C && printf '%s\n' "$out" >"$report"); then
    echo "FAIL: could not create $report exclusively"
    return 1
  fi
  if ((rc != 0)) || grep -q ': FAILED' <<<"$out" || ! grep -q 'within the 140s budget' <<<"$out"; then
    echo "FAIL: gobudget exit $rc; the suite must be all green within 140 s (this machine has $(getconf _NPROCESSORS_ONLN) CPUs)"
    return 1
  fi
}

ac2() {
  blackbox 2 ac2_tests_preserved_test.go &&
    (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s ./cmd/zn ./internal/cmd/dispatch ./internal/host ./internal/cmd/done ./internal/cmd/proofcache ./internal/modtest)
}

ac3() {
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "f0670's acceptance folder holds a .luau file: z-nile work is Go only" >&2
    return 1
  }
  blackbox 3 ac3_scope_and_hygiene_test.go &&
    (
      source "$FENCE" || exit 1
      cd "$PWD/go" || exit 1
      [[ -z $(gofmt -l cmd/zn internal/cmd/dispatch internal/host internal/cmd/done internal/cmd/proofcache internal/proofcache) ]] || {
        echo "gofmt -l is not empty on touched packages" >&2
        exit 1
      }
      GOTELEMETRY=off go vet ./... &&
        GOTELEMETRY=off pickman_signal_jail -- go run ./cmd/sigguard
    )
}

ac4() {
  blackbox 4 ac4_parallel_splits_test.go
}

check "AC1: gobudget --budget 140s judges uncached go test -count=1 ./... in z-nile/go all green within 140 s and writes .cache/f0670-gobudget.txt" verdict
check "AC2: no test function in the five targeted packages is lost or newly gated behind a build tag, and all five packages plus internal/modtest pass go test -count=1" ac2
check "AC3: no VCS backend interface, fake backend, or packfile reader is added in the diff, gobudget defaults to 90s, go.mod stays stdlib-only, and gofmt, go vet, and sigguard are clean" ac3
check "AC4: named serial chains in done, dispatch, proofcache, cmd/zn, and host are split/parallelized while keeping d0607's TestInitControlsUnderInheritedGitConfig cases intact" ac4

finish
