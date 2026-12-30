#!/usr/bin/env bash
# Acceptance checks for c0866. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/c0866 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0866"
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
  log=$(mktemp "${TMPDIR:-/tmp}/c0866-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false C0866_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "$want" "$A/c0866_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 60 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

hygiene_and_tests() {
  local cache
  [[ -z "$(gofmt -l "$PWD/go" "$A")" ]] || { gofmt -l "$PWD/go" "$A"; return 1; }
  cache=$(go_cache) || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" vet ./... || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" run ./cmd/sigguard . || return 1
  (source "$FENCE" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -timeout 300s \
      ./internal/cmd/guardutil ./internal/cmd/who ./internal/cmd/board \
      ./internal/cmd/approve ./internal/cmd/lessons ./internal/cmd/sync \
      ./internal/modtest) || return 1
}

check "AC1: zn board streams provenance frontmatter and encodes JSON/page in one buffer with unchanged provenance and low GC churn" gotest_ac 1 '^TestC0866AC1_BoardProvenanceAndJSONLowAlloc$'
check "AC2: zn sync --board-only uses subtree ls-tree, memoized short revs, and cached acceptance summaries with valid facts and low GC churn" gotest_ac 2 '^TestC0866AC2_SyncBoardOnlySubtreeAndChurn$'
check "AC3: zn sync --board-only short-circuits lessons.LoadRuled when no ruled lessons exist and still cites ruled lessons when present" gotest_ac 3 '^TestC0866AC3_LessonsLoadRuledShortCircuit$'
check "AC4: gofmt, go vet, sigguard, and touched Go package test suites pass" hygiene_and_tests

finish
