#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"

A="$SCRIPT_DIR/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0490"

OUT=
run_once() {
  [[ -n $OUT ]] && return 0
  OUT=$(mktemp "${TMPDIR:-/tmp}/f0490-acc.XXXXXX")
  trap '[[ -n ${OUT:-} ]] && rm -f "$OUT"' EXIT
  lune run tests/run -- --jobs 1 "$A/root-project.spec.luau" >"$OUT" 2>&1 || true
}

check_case() {
  local tag=$1
  run_once
  if grep -qE "could not load spec|worker exited|REPOSITORY CHANGED|FAIL .*${tag}" "$OUT"; then
    cat "$OUT"
    return 1
  fi
  grep -qE "^[0-9]+ passed, [0-9]+ failed, 1 spec files$" "$OUT" || { cat "$OUT"; return 1; }
}

check_ac5() {
  check_case "AC5:" && lune run tests/run -- --jobs 1 tests/tooling/root-project.spec.luau
}

check_go() {
  (
    cd "$ZN_ROOT/z-nile/go"
    GOCACHE="$ZN_ROOT/.cache/go-build" go test -v -count=1 -timeout 60s -run '^TestProjectForRootCatchAll$' ./cmd/zn/... | grep -q -- '--- PASS: TestProjectForRootCatchAll'
    GOCACHE="$ZN_ROOT/.cache/go-build" go test -count=1 -timeout 240s ./cmd/zn/... ./internal/host/...
  )
}

check "AC1: registry accepts single .trackers/__root__ and rejects duplicates, home key, or z-nile root" check_case "AC1:"
check "AC2: CLI directory fallback resolves catch-all root outside named homes while root list shows all" check_case "AC2:"
check "AC3: static ownership, watch-check, and affected selection isolate root vs named homes" check_case "AC3:"
check "AC4: runner, check.sh --plan, and ac.sh run at repo root when registered and refuse when absent" check_case "AC4:"
check "AC5: root project skills, watch/select/treehash unit invariants, and blast-radius isolation pass" check_ac5
check "AC6: Go front-door projectFor and checkData tests pass for .trackers/__root__" check_go
check "AC7: real repository registers no root project and docs describe optional .trackers/__root__" check_case "AC7:"

finish
