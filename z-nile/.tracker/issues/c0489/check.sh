#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"

# Promotion-safe acceptance path (zz-test): runs from z-nile/ home both before and after promotion.
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0489"

# Persist per-spec outputs across ac.sh subshells; allocate nothing in AC_LIST mode (F5).
CACHE_DIR=
if [[ -z ${AC_LIST:-} ]]; then
  CACHE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/c0489-check.XXXXXX")"
  trap '[[ -n ${CACHE_DIR:-} ]] && rm -rf "$CACHE_DIR"' EXIT
fi

run_spec() {
  local which="$1" spec="$2"
  local outFile="$CACHE_DIR/${which}.out"
  local rcFile="$CACHE_DIR/${which}.rc"
  if [[ -f $rcFile ]]; then
    return 0
  fi
  local rc=0
  (cd "$ZN_ROOT/z-nile" && lune run tests/run -- "$A/$spec") >"$outFile" 2>&1 || rc=$?
  printf '%s\n' "$rc" >"$rcFile"
  if [[ "$rc" -eq 75 ]]; then
    cat "$outFile" >&2
    exit 75
  fi
}

check_case() {
  local which="$1" tag="$2"
  local spec="layout-and-treehash.spec.luau"
  [[ "$which" == "B" ]] && spec="host-and-docs.spec.luau"
  run_spec "$which" "$spec"
  local outFile="$CACHE_DIR/${which}.out"
  local rc
  rc="$(cat "$CACHE_DIR/${which}.rc")"
  if grep -qE "could not load spec|worker exited|REPOSITORY CHANGED|FAIL .*${tag}" "$outFile"; then
    cat "$outFile" >&2
    return 1
  fi
  if [[ "$rc" -eq 0 ]]; then
    if ! grep -qE "passed, 0 failed" "$outFile"; then
      cat "$outFile" >&2
      return 1
    fi
    return 0
  fi
  if ! grep -qE "passed, [1-9][0-9]* failed" "$outFile"; then
    cat "$outFile" >&2
    return 1
  fi
  return 0
}

run_go() {
  perl -e '$SIG{HUP} = "DEFAULT"; $ENV{PATH} = join ":", grep { !m{/z-nile/bin/?$} } split /:/, ($ENV{PATH} // ""); exec @ARGV' -- env GOCACHE="$ZN_ROOT/.cache/go-build" go "$@"
}

check_go_host() {
  check_case "B" "AC4:" \
    && (cd "$ZN_ROOT/z-nile/go" && run_go test -count=1 -timeout 240s ./internal/host/... ./cmd/zn/...)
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
