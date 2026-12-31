#!/usr/bin/env bash
# Acceptance checks for f0876. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0876 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0876"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

gotest() {
  local ac=$1 want=$2 build_live=${3:-0} cache tmp bin livebin log rc=0 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0876 acceptance must hold no .luau files"; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  tmp=$(mktemp -d "$PWD/.cache/f0876-${ac}.XXXXXX") || return 1
  bin="$tmp/zn"
  livebin=""
  log="$tmp/test.log"
  if (cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off go build -o "$bin" ./cmd/zn) >"$log" 2>&1; then
    if [[ $build_live == 1 ]]; then
      livebin="$tmp/znlive"
      (cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off go build -o "$livebin" ./cmd/znlive) >>"$log" 2>&1 || rc=1
    fi
    if ((rc == 0)); then
      (
        source "$FENCE" &&
          cd "$PWD/go" &&
          GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off \
            F0876_ZN="$bin" F0876_ZNLIVE="$livebin" F0876_TOP="$ZN_ROOT" ZN_REAL_GIT="${ZN_REAL_GIT:-}" \
            pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$want" "$A/reports_acceptance_test.go"
      ) >"$log" 2>&1
      rc=$?
      if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
        tail -n 80 "$log"
        rc=1
      fi
    else
      tail -n 80 "$log"
    fi
  else
    tail -n 80 "$log"
    rc=1
  fi
  rm -rf "$tmp"
  return "$rc"
}

ac7() {
  gotest ac7 '^TestF0876AC7_' 0 || return 1
  node "$PWD/tests/tooling/app-surfaces.node.js" "$PWD/app" "$ZN_ROOT"
}

check "AC1: .models.toml configures [activities.progress-report] and zn report is registered sorted in nativeGoCommands with --help" gotest ac1 '^TestF0876AC1_' 0
check "AC2: zn report update collects rolling-14d and active quarter telemetry and writes to refs/zn/reports/* and .cache/live/reports/ without committing to main" gotest ac2 '^TestF0876AC2_' 0
check "AC3: prose grounding rejects unknown ticket IDs and falls back to prior valid prose or telemetry-only while keeping deterministic telemetry" gotest ac3 '^TestF0876AC3_' 0
check "AC4: UTC quarter rollover closes the finished quarter and refuses subsequent overwrites even with --force" gotest ac4 '^TestF0876AC4_' 0
check "AC5: concurrent zn report update --async calls coalesce via lockfile + dirty flag and done.go triggers report refresh detached" gotest ac5 '^TestF0876AC5_' 0
check "AC6: GET /api/reports and GET /api/reports/<key> serve pre-encoded JSON with gzip/ETag 304 and enforce 405/400/404/403 guards" gotest ac6 '^TestF0876AC6_' 1
check "AC7: #/reports mounts in data-view-slot=reports with SVG graphs and blocker links, passes app-surfaces.node.js, and clickable mockup exists" ac7

finish
