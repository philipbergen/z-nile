#!/usr/bin/env bash
# Acceptance checks for f0818. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0818 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0818"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

gotest() {
  local ac=$1 want=$2 cache tmp bin log rc=0 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0818 acceptance must hold no .luau files"; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  tmp=$(mktemp -d "$PWD/.cache/f0818-${ac}.XXXXXX") || return 1
  bin="$tmp/zn"
  log="$tmp/test.log"
  if (cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off go build -o "$bin" ./cmd/zn) >"$log" 2>&1; then
    (
      source "$FENCE" &&
        cd "$PWD/go" &&
        GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off \
          F0818_ZN="$bin" F0818_TOP="$ZN_ROOT" ZN_REAL_GIT="${ZN_REAL_GIT:-}" \
          pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$want" "$A/backtest_test.go"
    ) >"$log" 2>&1
    rc=$?
    if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
      tail -n 80 "$log"
      rc=1
    fi
  else
    tail -n 80 "$log"
    rc=1
  fi
  rm -rf "$tmp"
  return "$rc"
}

ac6() {
  gotest ac6 '^TestF0818AC6_' || return 1
  local cache tmp rc=0
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  tmp=$(mktemp -d "$PWD/.cache/f0818-ac6-suite.XXXXXX") || return 1
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off \
        go vet ./... &&
      GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off \
        go run ./cmd/sigguard . &&
      GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off \
        pickman_signal_jail -- go test -count=1 -timeout 300s -run '^(TestNativeGoCommands|TestAfterTheCutoverEveryCommandIsGo)$' ./cmd/zn ./internal/cmd/gostatus
  ) || rc=$?
  rm -rf "$tmp"
  return "$rc"
}

check "AC1: zn backtest runs supplied check commands on bind and direct pre-fix commits and main, reporting main pass/fail, runtime, and caught fraction in text and JSON" gotest ac1 '^TestF0818AC1_'
check "AC2: unresolvable defects are skipped with reasons, shared pre-fix commits execute once while crediting all matching defects, and --project scopes discovery including zero defects" gotest ac2 '^TestF0818AC2_'
check "AC3: multiple --check commands report independently in order, --limit evaluates the newest N defects, and --timeout terminates checks without counting timeouts as caught" gotest ac3 '^TestF0818AC3_'
check "AC4: backtest runs checks in a disposable shared scratch clone under .cache/.tmp/, isolates git hooks/origin/prompts, leaves the source repo untouched, and cleans up on exit" gotest ac4 '^TestF0818AC4_'
check "AC5: --help exits 0 with usage and invalid invocations exit 2 naming the offending flag or rule" gotest ac5 '^TestF0818AC5_'
check "AC6: backtest is registered sorted and unique in nativeGoCommands, marked readOnly in wave_d1, listed in wantsFrontDoor/main/stateutil, and go vet, sigguard, TestNativeGoCommands, and TestAfterTheCutoverEveryCommandIsGo pass" ac6

finish
