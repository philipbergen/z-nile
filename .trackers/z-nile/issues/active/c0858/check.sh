#!/usr/bin/env bash
# Acceptance checks for c0858. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/c0858 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0858"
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
  log=$(mktemp "${TMPDIR:-/tmp}/c0858-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false C0858_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "$want" "$A/c0858_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 60 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

hygiene_and_tests() {
  local cache f0643="$PWD/tests/acceptance/f0643" f0836="$PWD/tests/acceptance/f0836" w="$PWD/.cache/c0858-hygiene-$$-$RANDOM" rc=0
  [[ -z "$(gofmt -l "$PWD/go" "$A")" ]] || { gofmt -l "$PWD/go" "$A"; return 1; }
  cache=$(go_cache) || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" vet ./... || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" run ./cmd/sigguard . || return 1
  (source "$FENCE" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -timeout 300s \
      ./internal/gitx ./internal/store ./internal/cmd/query \
      ./internal/cmd/board ./internal/cmd/approve ./internal/cmd/work \
      ./internal/cmd/sync ./internal/modtest) || return 1
  mkdir -p "$w" || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    go -C "$PWD/go" build -o "$w/zn" ./cmd/zn || { rm -rf "$w"; return 1; }
  printf '{"Replace":{"%s":"%s"}}\n' "$PWD/go/internal/cmd/approve/f0836_dryrun_test.go" "$f0836/dryrun_test.go" >"$w/overlay.json"
  (source "$FENCE" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    ZN_F0836_BIN="$w/zn" ZN_F0836_TOP="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -timeout 300s -overlay "$w/overlay.json" -run '^TestF0836AC[123]_' ./internal/cmd/approve) || rc=1
  if ((rc == 0)); then
    (source "$FENCE" && cd "$PWD/go" &&
      GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
      F0643_TOP="$ZN_ROOT" F0643_ACCEPTANCE="$f0643" \
      pickman_signal_jail -- go test -count=1 -timeout 180s \
        -run '^(TestF0643AC1_TheReaderAnswersAsGitDoes|TestF0643AC5_TheModuleIsCleanAndDocumented|TestF0643AC5_PorttestAndItsCopiesAreUntouched)$' \
        "$f0643/ac1_reader_test.go" "$f0643/ac5_hygiene_test.go" "$f0643/helpers_test.go") || rc=1
  fi
  rm -rf "$w"
  return "$rc"
}

check "AC1: zn approve --dry-run reuses nativeRepo and pack/replace caches with low GC churn, zero repo mutation, and live refs/replace invalidation" gotest_ac 1 '^TestC0858AC1_ApproveDryRunCacheAndInvalidation$'
check "AC2: zn sync --board-only completes board.html and live facts with single-pass spend/tracker reuse and low GC churn" gotest_ac 2 '^TestC0858AC2_BoardRefreshSingleScanAndSpendReuse$'
check "AC3: zn work queue handles overlapping and sibling-prefix Touched modules without the PathOverlaps allocation storm" gotest_ac 3 '^TestC0858AC3_WorkQueuePathOverlapsAndParity$'
check "AC4: gofmt, go vet, sigguard, touched Go package suites, f0643 reader/hygiene checks, and f0836 dry-run checks pass" hygiene_and_tests

finish
