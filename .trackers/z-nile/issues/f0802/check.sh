#!/usr/bin/env bash
# Acceptance checks for f0802. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0802 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0802"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

gotest_file() { # <package dir under go/internal> <src file path> <overlay name> <pattern> <pass prefix> <want cases>
  local pkg=$1 src=$2 oname=$3 pattern=$4 prefix=$5 want=$6 w="$PWD/.cache/f0802-go-$$-$RANDOM" cache rc n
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
  cache=$(go_cache) || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" vet ./... || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" run ./cmd/sigguard . || return 1
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -timeout 600s ./internal/cmd/guardutil ./internal/cmd/work ./internal/porttest) || return 1
}

check "AC1: PreferOrder and MatchesPrefer stably reorder lists by exact ID or family without mutating entries" gotest_file cmd/guardutil "$A/prefer_order_test.go" f0802_prefer_order_test.go '^TestF0802AC1_' TestF0802AC1_ 1
check "AC2: preferred resolution preserves c0801 defaults, explicit exclusivity, review safety, and non-delegated checks" gotest_file cmd/guardutil "$A/prefer_order_test.go" f0802_prefer_order_test.go '^TestF0802AC2_' TestF0802AC2_ 1
check "AC3: zn work and zn work next validate --prefer/ZN_PREFER, emit mismatch prompt and unmatched notice, wait on mismatch, and leave .models.toml unchanged" gotest_file cmd/work "$A/work_prefer_test.go" f0802_work_prefer_test.go '^TestF0802AC3_' TestF0802AC3_ 1
check "AC4: Go hygiene and guardutil, work, and porttest suites pass" hygiene_and_tests

finish