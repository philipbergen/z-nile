#!/usr/bin/env bash
# Acceptance checks for c0516. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0516"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

gotest() {
  local ac=$1 want=$2 cache tmp bin log rc=0 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0516 acceptance must hold no .luau files"; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  tmp=$(mktemp -d "$PWD/.cache/c0516-${ac}.XXXXXX") || return 1
  bin="$tmp/zn"
  log="$tmp/test.log"
  if (cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off go build -buildvcs=false -o "$bin" ./cmd/zn) >"$log" 2>&1; then
    (
      source "$FENCE" &&
        cd "$PWD/go" &&
        GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off \
          C0516_ZN="$bin" C0516_TOP="$ZN_ROOT" ZN_REAL_GIT="${ZN_REAL_GIT:-}" \
          pickman_signal_jail -- go test -count=1 -timeout 120s -v -run "$want" "$A/bm25_test.go"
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

check "AC1: --for ranks non-core matches by Okapi BM25 over Problem+Design, caps at default 15 / --limit K, and preserves core lessons" gotest ac1 '^TestC0516AC1_'
check "AC2: --limit flag validation exits 2 on bad or standalone usage and docs name --limit" gotest ac2 '^TestC0516AC2_'

finish
