#!/usr/bin/env bash
# Acceptance checks for c0251. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0251 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0251"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

gotest_file() { # <package dir under go/internal> <src file path> <overlay name> <pattern> <pass prefix> <want cases>
  local pkg=$1 src=$2 oname=$3 pattern=$4 prefix=$5 want=$6 w="$PWD/.cache/c0251-go-$$-$RANDOM" cache rc n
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

ac6() {
  gotest_file cmd/guardutil "$A/root_seed_test.go" c0251_root_seed_test.go '^TestC0251AC6_' TestC0251AC6_ 1 || return 1
  local readme="README.md" rev="skills/zz-review/SKILL.md" s
  grep -qF -- "*exists* (c0251)" "$readme" || { echo "$readme missing *exists* (c0251)" >&2; return 1; }
  ! grep -qF -- "*captured* (c0251)" "$readme" || { echo "$readme still has *captured* (c0251)" >&2; return 1; }
  for s in "[families]" "[review]" "frontier" "--frontier"; do
    grep -qF -- "$s" "$rev" || { echo "$rev missing: $s" >&2; return 1; }
  done
  [[ -z "$(gofmt -l "$PWD/go" "$A")" ]] || { gofmt -l "$PWD/go" "$A"; return 1; }
  local cache
  cache=$(go_cache) || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" vet ./... || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" run ./cmd/sigguard . || return 1
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -timeout 600s ./internal/cmd/guardutil ./internal/cmd/dispatch ./internal/cmd/done ./internal/cmd/spendutil ./internal/dispatch)
}

check "AC1: [families] prefix table parses, merges, resolves longest prefix, and rejects invalid shapes" gotest_file cmd/guardutil "$A/families_test.go" c0251_families_test.go '^TestC0251AC1_' TestC0251AC1_ 1
check "AC2: pure 3-tier review pool picker stably partitions candidates by author and prior reviewer families without dropping Tier 3" gotest_file cmd/guardutil "$A/reviewpool_test.go" c0251_reviewpool_test.go '^TestC0251AC2_' TestC0251AC2_ 1
check "AC3: [review] frontier parses, merges, matches bare and @effort entries, and reports no-frontier-review" gotest_file cmd/guardutil "$A/frontier_test.go" c0251_frontier_test.go '^TestC0251AC3_' TestC0251AC3_ 1
check "AC4: dispatch proactively selects Tier 1 cross-family reviewers, prints pool/try/pick on --dry-run, filters PriorReviewers, supports --frontier filing, and returns ExitQuota (7) on frontier quota" gotest_file cmd/dispatch "$A/dispatch_pool_test.go" c0251_dispatch_pool_test.go '^TestC0251AC4_' TestC0251AC4_ 1
check "AC5: done enforces origin/main [review] frontier over completed >= minRound reviews and refuses weak/refute/aborted-only reviews with no-frontier-review" gotest_file cmd/done "$A/done_frontier_test.go" c0251_done_frontier_test.go '^TestC0251AC5_' TestC0251AC5_ 1
check "AC6: root .models.toml seeds [families] and [review] frontier, docs are updated, and Go hygiene and touched tests pass" ac6

finish
