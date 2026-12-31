#!/usr/bin/env bash
# Acceptance checks for d0881. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/d0881 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0881"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

gotest_ac() { # <pkg> <dest_name> <src_file> <pattern> <pass prefix> <want cases>
  local pkg=$1 dest=$2 src=$3 pattern=$4 prefix=$5 want=$6 w="$PWD/.cache/d0881-go-$$-$RANDOM" cache rc n
  cache=$(go_cache) || return 1
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf '{"Replace":{"%s":"%s"}}\n' "$PWD/go/$pkg/$dest" "$A/$src" >"$w/overlay.json"
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    unset GIT_OPTIONAL_LOCKS &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -v -timeout 300s -overlay "$w/overlay.json" -run "$pattern" "./$pkg") >"$w/out" 2>&1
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
  fmt_bad="$(gofmt -l "$PWD/go/internal/trackerindex" "$PWD/go/internal/cmd/worktree" "$A")" || return 1
  [[ -z $fmt_bad ]] || { printf '%s\n' "$fmt_bad"; return 1; }
  cache=$(go_cache) || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" vet ./internal/trackerindex ./internal/cmd/worktree || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" run ./cmd/sigguard ./internal/trackerindex || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" run ./cmd/sigguard ./internal/cmd/worktree || return 1
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/trackerindex ./internal/cmd/worktree ./internal/modtest) || return 1
}

check "AC1: trackerindex evalWorktreeStaged passes --no-optional-locks before status, defaults GIT_OPTIONAL_LOCKS=0 for read-only git calls without overriding explicit values, and never refreshes the linked worktree index" \
  gotest_ac internal/trackerindex d0881_acc_test.go trackerindex_locks_test.go '^TestD0881AC1_' TestD0881AC1_ 1
check "AC2: zn worktree passes --no-optional-locks before status, never refreshes the linked worktree index on dirty check, and preserves clean-switch and dirty-refuse behavior" \
  gotest_ac internal/cmd/worktree d0881_acc_test.go worktree_locks_test.go '^TestD0881AC2_' TestD0881AC2_ 1
check "AC3: Go hygiene passes (gofmt, go vet, sigguard, and ./internal/trackerindex, ./internal/cmd/worktree, ./internal/modtest tests)" hygiene

finish
