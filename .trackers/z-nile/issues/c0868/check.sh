#!/usr/bin/env bash
# Acceptance checks for c0868. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/c0868 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0868"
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
  log=$(mktemp "${TMPDIR:-/tmp}/c0868-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false C0868_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "$want" "$A/c0868_test.go") >"$log" 2>&1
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
      ./internal/cmd/spendutil ./internal/cmd/board \
      ./internal/cmd/metrics ./internal/cmd/stats \
      ./internal/cmd/sync ./internal/modtest) || return 1
}

check "AC1: cold HistoryRead streams a >60 MB diff (including >70 KiB lines) with low peak heap and identical warm replay" gotest_ac 1 '^TestC0868AC1_ColdHistoryReadStreamingLowPeak$'
check "AC2: HistoryRead and HistoryDoneDays preserve lifecycle timestamps, compaction-cut FirstAt exclusion, and >70 KiB line handling" gotest_ac 2 '^TestC0868AC2_HistoryAndDoneDaysParity$'
check "AC3: gofmt, go vet, sigguard, and touched Go package test suites pass" hygiene_and_tests

finish
