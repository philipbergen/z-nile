#!/usr/bin/env bash
# Acceptance checks for c0867. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/c0867 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0867"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

gotest_ac() {
  local ac=$1 want=$2 log rc unformatted name cache
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  cache=$(go_cache) || return 1
  log=$(mktemp "${TMPDIR:-/tmp}/c0867-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false C0867_TOP="$ZN_ROOT" C0867_ACCEPTANCE="$A" pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "$want" "$A/c0867_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 60 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

hygiene_and_tests() {
  local cache f0643="$PWD/tests/acceptance/f0643"
  [[ -z "$(gofmt -l "$PWD/go" "$A")" ]] || { gofmt -l "$PWD/go" "$A"; return 1; }
  cache=$(go_cache) || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" vet ./... || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" run ./cmd/sigguard . || return 1
  (source "$FENCE" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -timeout 300s \
      ./internal/gitx ./internal/cmd/cli ./internal/cmd/board \
      ./internal/cmd/approve ./internal/cmd/sync ./internal/cmd/work \
      ./internal/modtest) || return 1
  (source "$FENCE" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    F0643_TOP="$ZN_ROOT" F0643_ACCEPTANCE="$f0643" \
    pickman_signal_jail -- go test -count=1 -timeout 180s \
      -run '^(TestF0643AC1_TheReaderAnswersAsGitDoes|TestF0643AC5_TheModuleIsCleanAndDocumented|TestF0643AC5_PorttestAndItsCopiesAreUntouched)$' \
      "$f0643/ac1_reader_test.go" "$f0643/ac5_hygiene_test.go" "$f0643/helpers_test.go") || return 1
}

check "AC1: session caches canonicalDir and openNative with >=3x fewer allocations, parity with git, and uncached no-session Native" gotest_ac 1 '^TestC0867AC1_SessionCachesCanonicalDirAndOpenNative$'
check "AC2: session invalidates on mutating gitx ops, InvalidateSession, Reader stamp mismatch (c0858), and end(), with fail-closed IsReadOnlyGitArgs" gotest_ac 2 '^TestC0867AC2_SessionInvalidatesOnMutationAndClose$'
check "AC3: cli.GitRun uses session cache, eliminates double Native pass on fallthrough, and invalidates on mutating commands" gotest_ac 3 '^TestC0867AC3_CLIGitRunSessionAndInvalidation$'
check "AC4: gofmt, go vet, sigguard, touched Go package suites, and f0643 reader/hygiene checks pass" hygiene_and_tests

finish