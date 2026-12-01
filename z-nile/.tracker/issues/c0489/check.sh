#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"

# Run each behavioral acceptance spec once and assert per-AC case results (exit-75 propagation safe).
A="$HERE/acceptance"
OUT_A=""
RC_A=0
OUT_B=""
RC_B=0

run_once() {
  if [[ -n "$OUT_A" || "$RC_A" -ne 0 ]]; then return; fi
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
  local rc="$1" out="$2" tag="$3"
  if [[ "$rc" -eq 0 ]]; then
    return 0
  fi
  if printf '%s\n' "$out" | grep -q "could not load spec"; then
    printf '%s\n' "$out" >&2
    return 1
  fi
  if printf '%s\n' "$out" | grep -q "FAIL .*${tag}"; then
    printf '%s\n' "$out" >&2
    return 1
  fi
  if ! printf '%s\n' "$out" | grep -q "FAIL "; then
    printf '%s\n' "$out" >&2
    return 1
  fi
  return 0
}

check_go_host() {
  check_case "$RC_B" "$OUT_B" "AC4:" || return 1
  (cd "$ZN_ROOT/z-nile/go" && GOCACHE="$ZN_ROOT/.cache/go-build" go test -count=1 ./internal/host/... ./cmd/zn/...)
}

if [[ "${AC_LIST:-0}" != "1" ]]; then
  run_once
fi

check "AC1: real repository uses .trackers/<project>/ roots, retired <project>/.tracker, and home docs" \
  check_case "$RC_A" "$OUT_A" "AC1:"
check "AC2: git rev-parse REV:<project> is invariant to tracker writes and changes on home docs" \
  check_case "$RC_A" "$OUT_A" "AC2:"
check "AC3: lazy counter and watch-passed cutover migrate cleanly on first publish" \
  check_case "$RC_A" "$OUT_A" "AC3:"
check "AC4: Go host package tests pass under .trackers/ unification and in-repo detection" \
  check_go_host
check "AC5: meta-architecture specs read <home>/architecture.md and check.sh ignores **/.trackers/**" \
  check_case "$RC_B" "$OUT_B" "AC5:"
check "AC6: historical readers stay compatible across tracker/, <project>/.tracker/, and .trackers/<project>/" \
  check_case "$RC_B" "$OUT_B" "AC6:"
check "AC7: AGENTS.md, README, and skills document .trackers/<project>/ and home docs" \
  check_case "$RC_B" "$OUT_B" "AC7:"
check "AC8: CLI commands, roots reader, and affected selector work under .trackers/<project>/" \
  check_case "$RC_A" "$OUT_A" "AC8:"

finish
