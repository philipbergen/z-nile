#!/usr/bin/env bash
# Acceptance checks for f0421. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0421 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0421"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

gotest_file() { # <package dir under go/internal> <src file path> <overlay name> <pattern> <pass prefix> <want cases>
  local pkg=$1 src=$2 oname=$3 pattern=$4 prefix=$5 want=$6 w="$PWD/.cache/f0421-go-$$-$RANDOM" cache rc n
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

hygiene_and_root_specs() {
  local cache out rc=0
  [[ -z "$(gofmt -l "$PWD/go" "$A")" ]] || { gofmt -l "$PWD/go" "$A"; return 1; }
  cache=$(go_cache) || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" vet ./... || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" run ./cmd/sigguard . || return 1
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -timeout 600s ./internal/cmd/guardutil ./internal/cmd/model ./internal/cmd/dispatch ./internal/cmd/idea ./internal/cmd/work ./internal/cmd/doctor) || return 1
  out=$(env ZN_LUAU_SPECS=run lune run tests/run -- \
    tests/acceptance/c0494/lineup-invariants.spec.luau \
    tests/acceptance/c0500/promoted-specs.spec.luau \
    tests/acceptance/c0500/tooling-specs.spec.luau \
    tests/acceptance/c0492/docs-wording.spec.luau \
    tests/acceptance/f0612/model-defaults.spec.luau 2>&1) || rc=$?
  printf '%s\n' "$out"
  if ((rc != 0)) || printf '%s\n' "$out" | grep -qE -- 'skipped |0 passed'; then
    echo "promoted root lineup specs failed or skipped (exit $rc)" >&2
    return 1
  fi
}

check "AC1: catalog and offers resolve in strict preference order without leaking into explicit CLI lists" gotest_file cmd/guardutil "$A/catalog_offers_test.go" f0421_catalog_offers_test.go '^TestF0421AC1_' TestF0421AC1_ 1
check "AC2: shared callers and exact effort-carrying offers stay consistent across guardutil" gotest_file cmd/guardutil "$A/catalog_offers_test.go" f0421_catalog_offers_test.go '^TestF0421AC2_' TestF0421AC2_ 1
check "AC3: catalog guardrails fail closed for closer catalogs, unplaced or upward entries, duplicates, -fast, and missing offers" gotest_file cmd/guardutil "$A/catalog_offers_test.go" f0421_catalog_offers_test.go '^TestF0421AC3_' TestF0421AC3_ 1
check "AC4: root .models.toml carries the minimal catalog and offers seed with zero routing changes" gotest_file cmd/guardutil "$A/root_seed_test.go" f0421_root_seed_test.go '^TestF0421AC4_' TestF0421AC4_ 1
check "AC5: Go hygiene, touched package unit tests, and promoted root lineup specs pass" hygiene_and_root_specs

finish
