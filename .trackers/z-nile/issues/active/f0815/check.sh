#!/usr/bin/env bash
# Acceptance checks for f0815. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0815 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0815"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

gotest() {
  local ac=$1 want=$2 cache tmp bin log rc=0 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0815 acceptance must hold no .luau files"; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  tmp=$(mktemp -d "$PWD/.cache/f0815-${ac}.XXXXXX") || return 1
  bin="$tmp/zn"
  log="$tmp/test.log"
  printf '{"Replace":{"%s":"%s"}}\n' "$PWD/go/internal/web/f0815_ownership_test.go" "$A/ownership_test.go" >"$tmp/overlay.json"
  if (cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go build -o "$bin" ./cmd/zn) >"$log" 2>&1; then
    (
      source "$FENCE" &&
        cd "$PWD/go" &&
        GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
          F0815_ZN="$bin" F0815_TOP="$ZN_ROOT" ZN_REAL_GIT="${ZN_REAL_GIT:-}" \
          pickman_signal_jail -- go test -count=1 -timeout 300s -v -overlay "$tmp/overlay.json" -run "$want" ./internal/web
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

hygiene_and_tests() {
  local cache tmp rc=0
  [[ -z "$(gofmt -l "$PWD/go" "$A")" ]] || { gofmt -l "$PWD/go" "$A"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0815 acceptance must hold no .luau files"; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  tmp=$(mktemp -d "$PWD/.cache/f0815-ac5.XXXXXX") || return 1
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go vet ./... &&
      GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go run ./cmd/sigguard . &&
      GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
        pickman_signal_jail -- go test -count=1 -timeout 300s \
          ./internal/trackerfmt ./internal/cmd/query ./internal/cmd/audit \
          ./internal/cmd/livefacts ./internal/cmd/board ./internal/trackerindex \
          ./internal/web ./internal/modtest
  ) || rc=$?
  rm -rf "$tmp"
  return "$rc"
}

check "AC1: tributaries.toml accepts optional deadline, poc, and assignees while rejecting unknown keys, wrong types, invalid dates, blank poc, and empty or duplicate assignees" gotest ac1 '^TestF0815AC1_'
check "AC2: ticket frontmatter accepts optional assignees (omitted, empty, or bracketed list) while zn audit rejects unbracketed, empty, unterminated, control-char, or duplicate entries" gotest ac2 '^TestF0815AC2_'
check "AC3: trackerindex exposes tributary deadline, poc, and assignees on ThemesJSON and ticket assignees on UnitsJSON and ItemJSON (including member_items) with omitempty and safe invalid-field dropping" gotest ac3 '^TestF0815AC3_'
check "AC4: zn board writes ownership fields into themes.json and units.json and web.Handler serves and sanitizes /api/themes and /api/units" gotest ac4 '^TestF0815AC4_'
check "AC5: gofmt, go vet, sigguard, touched package unit tests, and internal/modtest pass with no .luau files under acceptance/" hygiene_and_tests

finish
