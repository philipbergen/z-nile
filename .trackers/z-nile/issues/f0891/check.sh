#!/usr/bin/env bash
# Acceptance checks for f0891. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0891 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0891"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

gotest_file() { # <package dir under go/internal> <src file path> <overlay name> <pattern> <pass prefix> <want cases>
  local pkg=$1 src=$2 oname=$3 pattern=$4 prefix=$5 want=$6 w="$PWD/.cache/f0891-go-$$-$RANDOM" cache rc n
  cache=$(go_cache) || return 1
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf '{"Replace":{"%s":"%s"}}\n' "$PWD/go/internal/$pkg/$oname" "$src" >"$w/overlay.json"
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -v -timeout 600s -overlay "$w/overlay.json" -run "$pattern" "./internal/$pkg") >"$w/out" 2>&1
  rc=$?
  cat "$w/out"
  n=$(grep -c -- "^--- PASS: $prefix" "$w/out")
  if ((rc != 0)) || [[ $n != "$want" ]] || grep -q -- '--- SKIP:' "$w/out"; then
    echo "$n $prefix cases passed (want $want), exit $rc" >&2
    rc=1
  fi
  rm -rf "$w"
  return "$rc"
}

hygiene_and_tests() {
  local cache
  [[ -z "$(gofmt -l "$PWD/go" "$A")" ]] || { gofmt -l "$PWD/go" "$A"; return 1; }
  git -C "$ZN_ROOT" diff --quiet origin/main -- .models.toml || { echo ".models.toml was modified" >&2; return 1; }
  cache=$(go_cache) || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" vet ./... || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" run ./cmd/sigguard . || return 1
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -timeout 600s \
      ./internal/cmd/guardutil ./internal/cmd/model ./internal/cmd/commit \
      ./internal/cmd/finish ./internal/cmd/status ./internal/cmd/work ./internal/modtest) || return 1
}

check "AC1: ModelTierRank and SessionSatisfies rank via catalog with CLI fallback, allow higher/equal, refuse lower/unrankable, and preserve review and prefer rules" gotest_file cmd/guardutil "$A/tier_rank_test.go" f0891_tier_rank_test.go '^TestF0891AC1_' TestF0891AC1_ 1
check "AC2: zn model allows higher/equal sessions with actual session attribution and refuses lower/unrankable sessions" gotest_file cmd/model "$A/model_guard_test.go" f0891_model_guard_test.go '^TestF0891AC2_' TestF0891AC2_ 1
check "AC3: zn commit, zn finish, and zn status allow higher/equal sessions, refuse lower/unrankable sessions, and record actual session model in spend rows" gotest_file cmd/commit "$A/lifecycle_spend_test.go" f0891_lifecycle_spend_test.go '^TestF0891AC3_' TestF0891AC3_ 1
check "AC4: zn work fanout accepts higher/equal sessions including catalog vs CLI tier mismatch and skips lower/unrankable sessions" gotest_file cmd/work "$A/fanout_tier_test.go" f0891_fanout_tier_test.go '^TestF0891AC4_' TestF0891AC4_ 1
check "AC5: Go hygiene, touched package test suites, and unchanged .models.toml pass" hygiene_and_tests

finish
