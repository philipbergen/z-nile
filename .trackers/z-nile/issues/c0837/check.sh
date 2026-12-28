#!/usr/bin/env bash
# Acceptance checks for c0837. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/c0837 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0837"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 want=$2 log rc unformatted name
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0837-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0837_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "$want" "$A/c0837_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 60 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac4() {
  local unformatted f0615="$PWD/tests/acceptance/f0615"
  unformatted=$(cd "$PWD/go" && gofmt -l internal/goaffected) || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off GOTOOLCHAIN=local go vet ./internal/goaffected ./internal/modtest && GOTELEMETRY=off GOTOOLCHAIN=local go run ./cmd/sigguard ./internal/goaffected && pickman_signal_jail -- go test -count=1 -timeout 120s ./internal/goaffected ./internal/modtest) || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off GOTOOLCHAIN=local F0615_TOP="$ZN_ROOT" F0615_ACCEPTANCE="$f0615" pickman_signal_jail -- go test -count=1 -timeout 120s -run '^TestF0615AC1_RowsEdgesAndTheAlwaysRunPackageOnTheRealModule$' "$f0615/ac1_goaffected_test.go" "$f0615/helpers_test.go")
}

check "AC1: unexercised leaf packages imported by cmd/zn exclude internal/porttest and internal/cmd/sync" gotest 1 '^TestC0837AC1_UnexercisedLeafExcludesPorttestAndSync$'
check "AC2: porttest-exercised packages not imported by internal/cmd/sync select internal/porttest without internal/cmd/sync, including transitive deps" gotest 2 '^TestC0837AC2_PorttestExercisedPackagesSelectPorttestOnly$'
check "AC3: direct cmd/zn changes, WatchedScripts rows seeding cmd/zn, and internal/cmd/sync retain their edges while cmd/zn tests stay local" gotest 3 '^TestC0837AC3_DirectCmdZnAndWatchedSeedsRetainEdges$'
check "AC4: gofmt, go vet, sigguard, goaffected/modtest suites, and f0615 real-module edge check pass" ac4

finish
