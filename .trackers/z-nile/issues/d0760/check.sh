#!/usr/bin/env bash
# Acceptance checks for d0760. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0760 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0760"
FENCE="$PWD/lib/fence.sh"
source "$PWD/lib/goenv.sh"

gotest() {
  local want=$1 tmp log rc unformatted cache name
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "d0760 acceptance must hold no .luau files"; return 1; }
  mkdir -p "$PWD/.cache" || return 1
  tmp=$(mktemp -d "$PWD/.cache/d0760-ac.XXXXXX") || return 1
  log="$tmp/out.log"
  cache="$(go_shared_cache "$PWD/.cache/go-build")"
  if ! (cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go build -o "$tmp/zn" ./cmd/zn) >"$log" 2>&1; then
    tail -n 80 "$log"
    rm -rf "$tmp"
    return 1
  fi
  (source "$FENCE" && cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off D0760_TOP="$ZN_ROOT" D0760_ZN="$tmp/zn" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/gocache_test.go") >"$log" 2>&1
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
  tmp=$(mktemp -d "$PWD/.cache/d0760-ac4.XXXXXX") || return 1
  cache="$(go_shared_cache "$PWD/.cache/go-build")"
  unformatted=$(cd "$PWD/go" && gofmt -l ./cmd/zn ./internal/gocache ./internal/cmd/gocache ./internal/modtest) || { rm -rf "$tmp"; return 1; }
  if [[ -n $unformatted ]]; then
    echo "gofmt: $unformatted"
    rm -rf "$tmp"
    return 1
  fi
  (
    source "$FENCE" && cd "$PWD/go" &&
      export GOCACHE="$cache" TMPDIR="$tmp" GOTMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off &&
      pickman_signal_jail -- go vet ./cmd/zn ./internal/gocache ./internal/cmd/gocache ./internal/modtest &&
      pickman_signal_jail -- go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 -timeout 300s ./cmd/zn ./internal/gocache ./internal/cmd/gocache ./internal/modtest
  )
  local rc=$?
  rm -rf "$tmp"
  return $rc
}

check "AC1: z-nile/settings.toml omits go_test_cache = on so zn settings reports off and check.sh emits -count=1" gotest '^TestD0760AC1_SettingsDisablesGoTestCache$'
check "AC2: -count=1 go test runs write zero # test log files into GOCACHE while preserving compiled cache entries" gotest '^TestD0760AC2_CountOneWritesNoTestLogAndKeepsBuildCache$'
check "AC3: zn gocache prune validates flags/paths, skips symlinks, and prunes only regular <64-hex>-d # test log files meeting --min-bytes" gotest '^TestD0760AC3_GoCachePruneContractAndSafety$'
check "AC4: touched Go packages pass gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest" ac4

finish
