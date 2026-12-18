#!/usr/bin/env bash
# Acceptance checks for d0651. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0651"

run_ac3() {
  lune run tests/run -- "$A/go-unit.spec.luau" || return 1
  (
    source "$ZN_ROOT/z-nile/lib/goenv.sh"
    source "$ZN_ROOT/z-nile/lib/fence.sh"
    cd "$ZN_ROOT/z-nile/go"
    test -z "$(gofmt -l internal/wrapper internal/cmd/guardutil internal/cmd/wrap internal/cmd/dispatch)" || return 1
    go vet ./internal/wrapper ./internal/cmd/guardutil ./internal/cmd/wrap ./internal/cmd/dispatch || return 1
    go run ./cmd/sigguard . || return 1
    out=$(pickman_signal_jail -- go test -v -count=1 ./internal/wrapper ./internal/cmd/guardutil ./internal/cmd/wrap ./internal/cmd/dispatch) || {
      printf '%s\n' "$out"
      return 1
    }
    for name in TestWrapperPathAndMarkerPredicates TestIsWrapperBinDirAndTool TestRefusesWrapperRealTool TestStepEnvironment TestNestedDispatchSkipsWrappersWithoutLegacyMarker; do
      if ! printf '%s\n' "$out" | grep -qF -- "--- PASS: $name "; then
        echo "missing --- PASS: $name in go test output" >&2
        return 1
      fi
    done
  )
}

check "AC1: nested ./zn dispatch with bin/ wrappers first on PATH resolves ZN_REAL_GIT and ZN_REAL_GH to non-wrapper binaries" lune run tests/run -- "$A/nested-dispatch.spec.luau"
check "AC2: bin/git, bin/gh, and ./zn wrap refuse self-referential, cross-wrapper, symlinked, and bare-name values with exit 2" lune run tests/run -- "$A/wrapper-refusal.spec.luau"
check "AC3: Go contract and unit tests, gofmt, go vet, and sigguard pass for wrapper, guardutil, wrap, and dispatch" run_ac3

finish
