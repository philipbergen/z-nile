#!/usr/bin/env bash
# Acceptance checks for d0653. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0653"

run_ac2() {
  lune run tests/run -- "$A/skills-and-live-root.spec.luau" || return 1
  (
    source "$ZN_ROOT/z-nile/lib/goenv.sh"
    source "$ZN_ROOT/z-nile/lib/fence.sh"
    GOCACHE=$(go_shared_cache "$PWD/.cache/go-build")
    export GOCACHE
    outer_live="$PWD/.cache/d0653-outer-live-root"
    mkdir -p "$outer_live"
    cd "$ZN_ROOT/z-nile/go"
    test -z "$(gofmt -l internal/cmd/skills internal/cmd/stateutil)" || return 1
    go vet ./internal/cmd/skills ./internal/cmd/stateutil || return 1
    go run ./cmd/sigguard . || return 1
    out=$(pickman_signal_jail -- env ZN_LIVE_ROOT="$outer_live" go test -v -count=1 ./internal/cmd/skills ./internal/cmd/stateutil) || {
      printf '%s\n' "$out"
      return 1
    }
    for name in TestRenameBlockLoads TestInProcessLiveDirRefusesDefaultUnderFence; do
      if ! printf '%s\n' "$out" | grep -qF -- "--- PASS: $name "; then
        echo "missing --- PASS: $name in go test output" >&2
        return 1
      fi
    done
  )
}

check "AC1: skills/renamed.go defines all 11 c0115 RenamedSkills and MoveMark natively in Go without reading deleted Luau" lune run tests/run -- "$A/skills-and-live-root.spec.luau"
check "AC2: stateutil ZN_LIVE_ROOT isolation contract and real-tree skills/stateutil Go tests pass under pickman_signal_jail with gofmt/vet/sigguard clean" run_ac2

finish
