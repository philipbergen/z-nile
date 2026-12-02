#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"

A="$SCRIPT_DIR/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0490"

# Persist spec output across ac.sh subshells; allocate nothing in AC_LIST mode.
CACHE_DIR=
if [[ -z ${AC_LIST:-} ]]; then
  CACHE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/f0490-check.XXXXXX")"
  trap '[[ -n ${CACHE_DIR:-} ]] && rm -rf "$CACHE_DIR"' EXIT
fi

run_once() {
  local outFile="$CACHE_DIR/acc.out"
  local rcFile="$CACHE_DIR/acc.rc"
  [[ -f $rcFile ]] && return 0
  local rc=0
  lune run tests/run -- --jobs 1 "$A/root-project.spec.luau" >"$outFile" 2>&1 || rc=$?
  printf '%s\n' "$rc" >"$rcFile"
  if [[ "$rc" -eq 75 ]]; then
    cat "$outFile" >&2
    exit 75
  fi
}

check_case() {
  local tag=$1
  run_once
  local outFile="$CACHE_DIR/acc.out"
  if grep -qE "could not load spec|worker exited|REPOSITORY CHANGED|FAIL .*${tag}" "$outFile"; then
    cat "$outFile"
    return 1
  fi
  grep -qE "^[0-9]+ passed, [0-9]+ failed, 1 spec files$" "$outFile" || { cat "$outFile"; return 1; }
}

check_ac5() {
  check_case "AC5:" && lune run tests/run -- --jobs 1 tests/tooling/root-project.spec.luau
}

run_go() {
  perl -e '$SIG{HUP} = "DEFAULT"; $ENV{PATH} = join ":", grep { !m{/z-nile/bin/?$} } split /:/, ($ENV{PATH} // ""); exec @ARGV' -- env GOCACHE="$ZN_ROOT/.cache/go-build" go "$@"
}

run_go_case() {
  local pkg=$1
  local name=$2
  local out
  out=$(run_go test -v -count=1 -timeout 60s -run "^${name}\$" "$pkg" 2>&1) || {
    printf '%s\n' "$out"
    return 1
  }
  case $out in
    *"--- PASS: ${name} "*) return 0 ;;
    *)
      printf '%s\n' "$out"
      return 1
      ;;
  esac
}

check_go() {
  (
    cd "$ZN_ROOT/z-nile/go" \
      && run_go_case ./cmd/zn/... TestProjectForRootCatchAll \
      && run_go_case ./internal/host/... TestCheckDataAllowsRootCatchAll \
      && run_go test -count=1 -timeout 240s ./cmd/zn/... ./internal/host/...
  )
}

check "AC1: registry accepts single .trackers/__root__ and rejects duplicates, home key, or z-nile root" check_case "AC1:"
check "AC2: CLI directory fallback resolves catch-all root outside named homes while root list shows all" check_case "AC2:"
check "AC3: static ownership, watch-check, watch-bootstrap, and affected selection isolate root vs named homes" check_case "AC3:"
check "AC4: top-level runner, specs.luau, stubbed check.sh, and ac.sh work at repo root without tests/run.luau or default.project.json, and refuse when unregistered" check_case "AC4:"
check "AC5: root project skills, watch/select/treehash/guard/scope unit invariants, and blast-radius isolation pass" check_ac5
check "AC6: Go front-door projectFor and checkData tests pass for .trackers/__root__" check_go
check "AC7: real repository registers no root project and docs describe optional .trackers/__root__" check_case "AC7:"

finish
