#!/usr/bin/env bash
# Acceptance checks for d0882. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/d0882 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0882"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

blackbox() {
  local n=$1 log rc unfmt cache
  unfmt=$(gofmt -l "$A/cap_deadlock_test.go") || return 1
  if [[ -n $unfmt ]]; then
    echo "FAIL: gofmt needed: $unfmt"
    return 1
  fi
  if [[ -n $(find "$A" -name '*.luau') ]]; then
    echo "FAIL: d0882 acceptance must hold no .luau files"
    return 1
  fi
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache" || return 1
  log=$(mktemp "$PWD/.cache/d0882-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOCACHE="$cache" GOTELEMETRY=off GOTOOLCHAIN=local D0882_TOP="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "^TestD0882AC${n}_" "$A/cap_deadlock_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestD0882AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: origin/main design: ready with unquoted reviews rebases minRound once and stops rebasing once a Design record:-quoted review lands" blackbox 1
check "AC2: staged issue at epoch cap N with Verdict: changes, all-fixed refute, and passing checks gets round N+1 and passes prepared after approval" blackbox 2
check "AC3: reopen epoch closes immediately after round N+1 (round N+2 refused without invoking CLI; validateLatestRound stays strict)" blackbox 3
check "AC4: cap verification round N+1 is refused when refute is non-fixed, open human question exists, or check-design/explain/decision check fails" blackbox 4
check "AC5: unmerged stage or worktree edits to rework.md, design:, or review files never change DesignMinRound" blackbox 5

finish
