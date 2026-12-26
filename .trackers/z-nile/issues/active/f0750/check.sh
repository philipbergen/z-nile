#!/usr/bin/env bash
# Acceptance checks for f0750. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0750 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0750"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

gotest() {
  local ac=$1 want=$2 cache tmp bin log rc=0 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0750 acceptance must hold no .luau files"; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  tmp=$(mktemp -d "$PWD/.cache/f0750-${ac}.XXXXXX") || return 1
  bin="$tmp/zn"
  log="$tmp/test.log"
  if (cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off go build -o "$bin" ./cmd/zn) >"$log" 2>&1; then
    (
      source "$FENCE" &&
        cd "$PWD/go" &&
        GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off \
          F0750_ZN="$bin" F0750_TOP="$ZN_ROOT" ZN_REAL_GIT="${ZN_REAL_GIT:-}" \
          pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$want" "$A/tributary_describe_test.go"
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
  gotest ac6 '^TestF0750AC6_' || return 1
  local cache tmp rc=0
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  tmp=$(mktemp -d "$PWD/.cache/f0750-ac6-suite.XXXXXX") || return 1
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

check "AC1: tributary-describe generates, caches under .cache/tributary-descriptions/, prints descriptions, hits cache on unchanged state, invalidates on ticket change, and regenerates with --force" gotest ac1 '^TestF0750AC1_'
check "AC2: --project and --tributary scope generation and output, --json emits structured entries, --help exits 0, and malformed/missing tributaries.toml or bad flags fail closed" gotest ac2 '^TestF0750AC2_'
check "AC3: cache hash ignores volatile claim-stamp phrase churn, LLM failures preserve existing cache, corrupt cache recovers, and symlinked cache files fail closed" gotest ac3 '^TestF0750AC3_'
check "AC4: zn land and rebalance-tributaries --apply trigger non-blocking refresh quietly, skip unsorted and preview-only runs, and succeed cleanly on LLM failure" gotest ac4 '^TestF0750AC4_'
check "AC5: zn done triggers non-blocking refresh for landed raft tributaries quietly without delaying or failing the landing" gotest ac5 '^TestF0750AC5_'
check "AC6: nativeGoCommands registers tributary-describe sorted and duplicate-free, wave_d1/main/stateutil wire and document it, and go vet, sigguard, TestNativeGoCommands, and TestAfterTheCutoverEveryCommandIsGo pass" ac6

finish