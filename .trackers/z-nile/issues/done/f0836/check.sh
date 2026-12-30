#!/usr/bin/env bash
# Acceptance checks for f0836. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/f0836 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0836"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

gotest_ac() { # <pattern> <pass prefix> <want cases>
  local pattern=$1 prefix=$2 want=$3 w="$PWD/.cache/f0836-go-$$-$RANDOM" cache rc n zn_bin=""
  cache=$(go_cache) || return 1
  rm -rf "$w"
  mkdir -p "$w" || return 1
  zn_bin="$w/zn"
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    go -C "$PWD/go" build -o "$zn_bin" ./cmd/zn || { rm -rf "$w"; return 1; }
  printf '{"Replace":{"%s":"%s"}}\n' "$PWD/go/internal/cmd/approve/f0836_dryrun_test.go" "$A/dryrun_test.go" >"$w/overlay.json"
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    ZN_F0836_BIN="$zn_bin" ZN_F0836_TOP="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -v -timeout 600s -overlay "$w/overlay.json" -run "$pattern" ./internal/cmd/approve) >"$w/out" 2>&1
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
    pickman_signal_jail -- go test -count=1 -timeout 600s \
      ./internal/cmd/approve ./internal/boundcmd ./internal/cmd/guardbash \
      ./internal/cmd/stateutil ./cmd/zn ./internal/modtest) || return 1
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -timeout 600s -run '^TestPortGolden/approve' ./internal/porttest) || return 1
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    C0692_TOP="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -timeout 120s "$ZN_ROOT/z-nile/tests/acceptance/c0692/docs_test.go") || return 1
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    C0713_TOP="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -timeout 120s "$ZN_ROOT/z-nile/tests/acceptance/c0713/negation_test.go") || return 1
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    F0339_TOP="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -timeout 120s "$ZN_ROOT/z-nile/tests/acceptance/f0339/docs_and_template_test.go") || return 1
}

check "AC1: zn approve --dry-run <id> exits 0 and prints the exact command with zero mutations across main, worktree, pending-main, origin-layer, and already-approved targets" gotest_ac '^TestF0836AC1_' TestF0836AC1_ 1
check "AC2: zn approve --dry-run <id> exits non-zero and prints the exact blocker read-only for precondition, dirty, branch, explainer, rework, staged, compaction, remote-drift, and non-fast-forward failures" gotest_ac '^TestF0836AC2_' TestF0836AC2_ 1
check "AC3: zn approve --dry-run resolves active issues, checks commit-order PostApprovalEdits and approval: both post-code, handles batches, and refuses bad flags or raft scopes" gotest_ac '^TestF0836AC3_' TestF0836AC3_ 1
check "AC4: agents and ZN_DISPATCH=1 may run zn approve --dry-run in guard-bash and zn approve while mutating forms stay blocked" gotest_ac '^TestF0836AC4_' TestF0836AC4_ 1
check "AC5: AGENTS.md, zz-rules, and z-approve require zn approve --dry-run before asking the owner, and help text documents --dry-run" gotest_ac '^TestF0836AC5_' TestF0836AC5_ 1
check "AC6: gofmt, go vet, sigguard, touched Go package tests, and c0692/c0713/f0339 doc checks pass" hygiene_and_tests

finish
