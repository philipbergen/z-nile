#!/usr/bin/env bash
# Acceptance checks for c0440. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0440 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0440"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

gotest() {
  local ac=$1 want=$2 cache tmp log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0440 acceptance must hold no .luau files"; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache" || return 1
  tmp=$(mktemp -d "$PWD/.cache/c0440-ac${ac}.XXXXXX") || return 1
  log="$tmp/test.log"
  if ! (cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go build -o "$tmp/zn" ./cmd/zn) >"$log" 2>&1; then
    tail -n 40 "$log"
    rm -rf "$tmp"
    return 1
  fi
  (source "$FENCE" && cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false C0440_ZN="$tmp/zn" pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "$want" "$A/cd_chain_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -rf "$tmp"
    return 1
  fi
  rm -rf "$tmp"
}

ac4() {
  local cache tmp rc unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache" || return 1
  tmp=$(mktemp -d "$PWD/.cache/c0440-ac4.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go vet ./... && GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go run ./cmd/sigguard . && GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/boundcmd ./internal/cmd/guardbash ./internal/cmd/hook ./internal/modtest)
  rc=$?
  rm -rf "$tmp"
  return "$rc"
}

check "AC1: hook refuses ;, newline, ||, single &, and direct pipe after cd across shell forms on Claude and agy, advising && or absolute path" gotest 1 '^TestC0440AC1_'
check "AC2: hook allows unbroken && chains after cd, pipes inside an && step, pre-cd operators, redirections, comments, continuations, and trailing separators" gotest 2 '^TestC0440AC2_'
check "AC3: hook ignores refused operators inside quotes, cd-free command substitutions, and non-shell heredoc bodies, while refusing commands after heredoc terminators" gotest 3 '^TestC0440AC3_'
check "AC4: Go hygiene and boundcmd, guardbash, hook, and modtest suites pass (preserving existing guard rules)" ac4

finish
