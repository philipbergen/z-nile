#!/usr/bin/env bash
# Acceptance checks for f0729. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0729 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0729"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

gotest() {
  local ac=$1 want=$2 cache tmp bin log rc=0 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0729 acceptance must hold no .luau files"; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  tmp=$(mktemp -d "$PWD/.cache/f0729-${ac}.XXXXXX") || return 1
  bin="$tmp/zn"
  log="$tmp/test.log"
  if (cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off go build -o "$bin" ./cmd/zn) >"$log" 2>&1; then
    (
      source "$FENCE" &&
        cd "$PWD/go" &&
        GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off \
          F0729_ZN="$bin" F0729_TOP="$ZN_ROOT" ZN_REAL_GIT="${ZN_REAL_GIT:-}" \
          pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$want" "$A/rebalance_test.go"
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
  gotest ac6 '^TestF0729AC6_' || return 1
  local cache tmp rc=0
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  tmp=$(mktemp -d "$PWD/.cache/f0729-ac6-suite.XXXXXX") || return 1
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

check "AC1: preview selects only unassigned or absent open idle backlog tickets, prints assignments, makes no writes, and prints nothing to rebalance when none qualify" gotest ac1 '^TestF0729AC1_'
check "AC2: selection skips active, done, retired, closed, preparing, live-raft member, already-valid, and tributary_pinned tickets" gotest ac2 '^TestF0729AC2_'
check "AC3: deterministic matching reads tributaries.toml read-only, fails closed on malformed/empty/missing config, applies cohort > upstream depends_on > TF-IDF cosine similarity > reverse depends_on > fallback precedence, prefers distinctive high-IDF terms over long generic purposes, and matches tributary member centroids" gotest ac3 '^TestF0729AC3_'
check "AC4: --apply refuses in main checkout, writes in linked worktree after previewing, edits only tributary: losslessly, is idempotent, and fails closed on malformed frontmatter before writing" gotest ac4 '^TestF0729AC4_'
check "AC5: --project scopes to one project and invalid flags/arguments exit non-zero while --help prints usage and exits 0" gotest ac5 '^TestF0729AC5_'
check "AC6: nativeGoCommands registers rebalance-tributaries sorted and duplicate-free, wave_d1/main/render wire and document it, and TestNativeGoCommands and TestAfterTheCutoverEveryCommandIsGo pass" ac6

finish
