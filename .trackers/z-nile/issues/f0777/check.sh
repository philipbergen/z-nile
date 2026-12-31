#!/usr/bin/env bash
# Acceptance checks for f0777. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/f0777 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0777"
FENCE="$PWD/lib/fence.sh"

# blackbox <n> <file>: run AC n's single Go acceptance test inside the signal jail; must pass and never skip.
blackbox() {
  local n=$1 file=$2 log rc
  mkdir -p "$PWD/.cache" || return 1
  log=$(mktemp "$PWD/.cache/f0777-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0777_TOP="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "^TestF0777AC${n}_" "$A/$file") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestF0777AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac1() {
  blackbox 1 ac1_vcs_contract_test.go
}

ac2() {
  blackbox 2 ac2_migration_and_boundaries_test.go &&
    (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 180s \
      ./internal/vcs ./internal/gitx ./internal/modtest \
      ./internal/cmd/dispatch ./internal/cmd/approve ./internal/cmd/done ./internal/cmd/land \
      ./internal/cmd/salvage ./internal/cmd/compact ./internal/cmd/sync ./internal/cmd/commit \
      ./internal/cmd/rework ./internal/cmd/work ./internal/cmd/fold ./internal/cmd/restack \
      ./internal/cmd/recombine ./internal/cmd/ready ./internal/cmd/proofcache)
}

# AC3: gobudget judges uncached go test -count=1 ./... all green within 35 s on this 18-core Mac.
verdict() {
  source "$FENCE" || return 1
  local g="$PWD/go" out rc report="$ZN_ROOT/.cache/f0777-gobudget.txt"
  out=$(cd "$g" && GOTELEMETRY=off pickman_signal_jail -- go run ./cmd/gobudget --budget 35s 2>&1)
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
  if ((rc != 0)) || grep -q ': FAILED' <<<"$out" || ! grep -q 'within the 35s budget' <<<"$out"; then
    echo "FAIL: gobudget exit $rc; the suite must be all green within 35 s (this machine has $(getconf _NPROCESSORS_ONLN) CPUs)"
    return 1
  fi
}

ac4() {
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "f0777's acceptance folder holds a .luau file: z-nile work is Go only" >&2
    return 1
  }
  blackbox 4 ac4_hygiene_and_failclosed_test.go &&
    (
      source "$FENCE" || exit 1
      cd "$PWD/go" || exit 1
      [[ -z $(gofmt -l .) ]] || {
        echo "gofmt -l . is not empty in z-nile/go" >&2
        exit 1
      }
      GOTELEMETRY=off go vet ./... &&
        GOTELEMETRY=off pickman_signal_jail -- go run ./cmd/sigguard &&
        GOTELEMETRY=off pickman_signal_jail -- go test -count=1 ./internal/modtest
    )
}

check "AC1: internal/vcs defines Backend, Real, Memory, WithBackend, FromContext, and DispatchGit, passes the shared contract suite, wires production seams, and runs Memory and seam tests with zero real git subprocesses" ac1
check "AC2: all 15 targeted internal/cmd/* packages reach internal/vcs across migrated tests, retain real-git E2E boundary tests, preserve existing tests and build constraints, and pass go test -count=1" ac2
check "AC3: gobudget --budget 35s judges uncached go test -count=1 ./... in z-nile/go all green within 35 s and writes .cache/f0777-gobudget.txt" verdict
check "AC4: go.mod stays stdlib-only, gobudget defaults to 90s, DispatchGit fails closed on unsupported commands without spawning git, and gofmt, go vet, sigguard, and modtest are clean" ac4

finish
