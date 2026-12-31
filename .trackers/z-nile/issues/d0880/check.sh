#!/usr/bin/env bash
# Acceptance checks for d0880. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/d0880 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0880"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

gotest_ac() { # <pattern> <pass prefix> <want cases>
  local pattern=$1 prefix=$2 want=$3 w="$PWD/.cache/d0880-go-$$-$RANDOM" cache rc n
  cache=$(go_cache) || return 1
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf '{"Replace":{"%s":"%s"}}\n' "$PWD/go/internal/cmd/approve/d0880_acc_test.go" "$A/index_lock_test.go" >"$w/overlay.json"
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -v -timeout 300s -overlay "$w/overlay.json" -run "$pattern" ./internal/cmd/approve) >"$w/out" 2>&1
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

hygiene() {
  local cache fmt_bad
  fmt_bad="$(gofmt -l "$PWD/go/internal/cmd/approve" "$A")" || return 1
  [[ -z $fmt_bad ]] || { printf '%s\n' "$fmt_bad"; return 1; }
  cache=$(go_cache) || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" vet ./internal/cmd/approve || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" run ./cmd/sigguard ./internal/cmd/approve || return 1
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/cmd/approve ./internal/modtest) || return 1
}

check "AC1: work.record and commitWorktreeBatch retry transient index.lock contention with bounded backoff and succeed when the lock clears" gotest_ac '^TestD0880AC1_' TestD0880AC1_ 1
check "AC2: work.record and commitWorktreeBatch preserve stale index.lock, roll back written/created approval.md and provenance.md on failure, and leave the worktree clean for retry" gotest_ac '^TestD0880AC2_' TestD0880AC2_ 1
check "AC3: work.record and commitWorktreeBatch unstage target paths via git reset HEAD -- and restore/remove files when git commit fails after git add" gotest_ac '^TestD0880AC3_' TestD0880AC3_ 1
check "AC4: Go hygiene passes (gofmt, go vet, sigguard, and ./internal/cmd/approve + ./internal/modtest tests)" hygiene

finish
