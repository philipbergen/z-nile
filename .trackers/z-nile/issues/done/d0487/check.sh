#!/usr/bin/env bash
# Acceptance checks for d0487. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0487 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0487"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_ac() {
  local name="$1" run_re="$2" cache t log rc=0 passed
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/d0487-${name}.XXXXXX") || return 1
  log="$t/go-test.log"
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$run_re" "$A/restack_test.go"
  ) >"$log" 2>&1 || rc=$?
  passed="$(grep -c -- '^--- PASS: TestAC' "$log" || true)"
  if ((rc != 0)) || grep -q -- '^--- SKIP: TestAC' "$log" || ((passed < 1)); then
    cat "$log"
    echo "want 1 passing test matching $run_re, got $passed (go test exit $rc)"
    rm -rf "$t"
    return 1
  fi
  rm -rf "$t"
  return 0
}

check_go_hygiene() {
  local cache t fmt rc=0
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/d0487-hygiene.XXXXXX") || return 1
  fmt=$(gofmt -l "$A" "$PWD/go/internal/cmd/deliveryutil" "$PWD/go/internal/cmd/restack") || { rm -rf "$t"; return 1; }
  if [[ -n $fmt ]]; then
    echo "gofmt needed: $fmt"
    rm -rf "$t"
    return 1
  fi
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        go vet ./internal/cmd/deliveryutil ./internal/cmd/restack &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        pickman_signal_jail -- go test -count=1 ./internal/cmd/deliveryutil ./internal/cmd/restack
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

check "AC1: unfinished layer without tracker: start whose tip starts with <issue>: preserves earlier commits during restack" run_ac ac1 '^TestAC1_UnfinishedLayerWithoutStartPreservesEarlierCommits$'
check "AC2: unfinished layer with tracker: start and multiple <issue>: commits preserves all commits during restack" run_ac ac2 '^TestAC2_UnfinishedLayerWithStartPreservesAllCommits$'
check "AC3: finished layer stacked on a moved lower layer (with post-finish commit) rebases only its own finish and post-finish commits" run_ac ac3 '^TestAC3_FinishedLayerRebasesOnlyFinishCommit$'
check "AC4: gofmt, go vet, and Go tests pass for deliveryutil, restack, and d0487 acceptance" check_go_hygiene

finish
