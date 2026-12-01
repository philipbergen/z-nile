#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"

# Promotion-safe acceptance path (zz-test): runs from z-nile/ home both before and after promotion.
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0489"

RAN=0
OUT_A=""
RC_A=0
OUT_B=""
RC_B=0

run_once() {
  if [[ "$RAN" -eq 1 ]]; then return; fi
  RAN=1
  set +e
  OUT_A="$(cd "$ZN_ROOT/z-nile" && lune run tests/run -- "$A/layout-and-treehash.spec.luau" 2>&1)"
  RC_A=$?
  OUT_B="$(cd "$ZN_ROOT/z-nile" && lune run tests/run -- "$A/host-and-docs.spec.luau" 2>&1)"
  RC_B=$?
  set -e
  if [[ "$RC_A" -eq 75 || "$RC_B" -eq 75 ]]; then
    printf '%s\n%s\n' "$OUT_A" "$OUT_B" >&2
    exit 75
  fi
}

check_case() {
  local which="$1" tag="$2"
  run_once
  local rc out
  if [[ "$which" == "A" ]]; then
    rc="$RC_A"; out="$OUT_A"
  else
    rc="$RC_B"; out="$OUT_B"
  fi
  if printf '%s\n' "$out" | grep -qE "could not load spec|worker exited|REPOSITORY CHANGED|FAIL .*${tag}"; then
    printf '%s\n' "$out" >&2
    return 1
  fi
  if [[ "$rc" -eq 0 ]]; then
    if ! printf '%s\n' "$out" | grep -qE "passed, 0 failed"; then
      printf '%s\n' "$out" >&2
      return 1
    fi
    return 0
  fi
  if ! printf '%s\n' "$out" | grep -qE "passed, [1-9][0-9]* failed"; then
    printf '%s\n' "$out" >&2
    return 1
  fi
  return 0
}

check_go_host() {
  check_case "B" "AC4:" || return 1
  (cd "$ZN_ROOT/z-nile/go" && GOCACHE="$ZN_ROOT/.cache/go-build" go test -count=1 -timeout 240s ./internal/host/... ./cmd/zn/...)
}

check "AC1: real repository uses .trackers/<project>/ roots, retired <project>/.tracker, and home docs" \
  check_case "A" "AC1:"
check "AC2: git rev-parse REV:<project> is invariant to tracker writes and scoped done skips sibling tracker moves" \
  check_case "A" "AC2:"
check "AC3: lazy counter and watch-passed cutover migrate cleanly and broker rejects watch-passed and post-cutover old counter" \
  check_case "A" "AC3:"
check "AC4: Go host package tests pass under .trackers/ unification, reserved names, and in-repo detection" \
  check_go_host
check "AC5: meta-architecture specs read <home>/architecture.md, home.luau checks .trackers/<name>/.luaurc, and check.sh ignores **/.trackers/**" \
  check_case "B" "AC5:"
check "AC6: historical readers follow items across tracker/, <project>/.tracker/, and .trackers/<project>/ plus .trackers/compaction.txt" \
  check_case "B" "AC6:"
check "AC7: AGENTS.md, README, templates, and all skills document .trackers/<project>/ and home docs without stale paths" \
  check_case "B" "AC7:"
check "AC8: CLI inDir, roots, affected selector, and sequestered game aliases work under .trackers/<project>/" \
  check_case "A" "AC8:"

finish
