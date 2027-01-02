#!/usr/bin/env bash
# Acceptance checks for d0887. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0887 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0887"
FENCE="$PWD/lib/fence.sh"
source "$PWD/lib/goenv.sh"

gotest() {
  local want=$1 tmp log rc unformatted cache name
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "d0887 acceptance must hold no .luau files"; return 1; }
  mkdir -p "$PWD/.cache" || return 1
  tmp=$(mktemp -d "$PWD/.cache/d0887-ac.XXXXXX") || return 1
  log="$tmp/out.log"
  cache="$(go_shared_cache "$PWD/.cache/go-build")"
  if ! (cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go build -o "$tmp/zn" ./cmd/zn) >"$log" 2>&1; then
    tail -n 80 "$log"
    rm -rf "$tmp"
    return 1
  fi
  (source "$FENCE" && cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off D0887_TOP="$ZN_ROOT" D0887_ZN="$tmp/zn" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/testcache_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name} \(" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -rf "$tmp"
    return 1
  fi
  rm -rf "$tmp"
}

ac4() {
  local cache tmp unformatted
  mkdir -p "$PWD/.cache" || return 1
  tmp=$(mktemp -d "$PWD/.cache/d0887-ac4.XXXXXX") || return 1
  cache="$(go_shared_cache "$PWD/.cache/go-build")"
  unformatted=$(cd "$PWD/go" && gofmt -l ./cmd/zn ./internal/gocache ./internal/cmd/gocache ./internal/modtest) || { rm -rf "$tmp"; return 1; }
  if [[ -n $unformatted ]]; then
    echo "gofmt: $unformatted"
    rm -rf "$tmp"
    return 1
  fi
  (
    source "$FENCE" && cd "$PWD/go" &&
      export GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off &&
      pickman_signal_jail -- go vet ./cmd/zn ./internal/gocache ./internal/cmd/gocache ./internal/modtest &&
      pickman_signal_jail -- go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 -timeout 300s ./cmd/zn ./internal/gocache ./internal/cmd/gocache ./internal/modtest &&
      pickman_signal_jail -- go test -count=1 -timeout 300s -run '^TestZnGuardsTwin/cache-paths$' ./internal/znguards/repoguards
  )
  local rc=$?
  rm -rf "$tmp"
  return $rc
}

check "AC1: 2000-stat fixture through go_test_guarded with go_test_cache=on writes 0 testlog bytes, keeps .a entries, and hits cache on run 2" gotest '^TestD0887AC1_GoTestGuardedCachesWithoutTestLog$'
check "AC2: zn gocache test-plan and test-record invalidate on input/env changes, ignore TMPDIR changes, and fail closed" gotest '^TestD0887AC2_TestCacheInvalidationAndFailClosed$'
check "AC3: settings.toml omits go_test_cache=on, go_test_flags keeps c0609/d0760 contract, and go_test_guarded falls back fail-closed to -count=1" gotest '^TestD0887AC3_SettingsAndFallbackContracts$'
check "AC4: touched Go packages pass gofmt, go vet, cmd/sigguard, go test -count=1, and TestZnGuardsTwin/cache-paths" ac4

finish
