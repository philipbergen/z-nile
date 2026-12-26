#!/usr/bin/env bash
# Acceptance checks for c0784. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0784 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0784"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local want=$1 name log rc unformatted
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0784 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0784-ac2.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0784_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "$want" "$A/drifted_specs_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |\$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: all eight drifted promoted Luau acceptance specs plus c0581/docs.spec.luau and c0049/spec-isolation.spec.luau pass under ZN_LUAU_SPECS=run" \
  env ZN_LUAU_SPECS=run lune run tests/run -- \
  tests/acceptance/c0116/docs.spec.luau \
  tests/acceptance/c0117/docs.spec.luau \
  tests/acceptance/c0172/narrowed.spec.luau \
  tests/acceptance/c0458/docs.spec.luau \
  tests/acceptance/c0523/ready-stop-start.spec.luau \
  tests/acceptance/c0547/stack-checkdesign-lessons-trace.spec.luau \
  tests/acceptance/c0611/go-and-docs.spec.luau \
  tests/acceptance/f0464/docs.spec.luau \
  tests/acceptance/c0581/docs.spec.luau \
  tests/acceptance/c0049/spec-isolation.spec.luau

check "AC2: the eight overridden specs keep their pinned contracts, c0172 digests match live files, c0611 matches gostatus_test.go's live command count, and wrapper-spec anchors stay intact" \
  gotest '^TestC0784AC2_OverriddenSpecsRetainPinnedContracts$'

finish
