#!/usr/bin/env bash
# Acceptance checks for d0653. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0653"

run_ac2() {
  (
    source "$ZN_ROOT/z-nile/lib/goenv.sh"
    source "$ZN_ROOT/z-nile/lib/fence.sh"
    cd "$ZN_ROOT/z-nile/go"
    test -z "$(gofmt -l internal/cmd/skills internal/cmd/stateutil)" || return 1
    go vet ./internal/cmd/skills ./internal/cmd/stateutil || return 1
    go run ./cmd/sigguard . || return 1
    out=$(pickman_signal_jail -- env ZN_LIVE_ROOT=/tmp/d0653-outer-live-root go test -v -count=1 ./internal/cmd/skills ./internal/cmd/stateutil) || {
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
check "AC2: skills and stateutil Go tests pass under pickman_signal_jail with ZN_LIVE_ROOT set, and gofmt/vet/sigguard are clean" run_ac2

finish
