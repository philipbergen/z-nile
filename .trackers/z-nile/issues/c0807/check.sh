#!/usr/bin/env bash
# Acceptance checks for c0807. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0807 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0807"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

run_ac() {
  local run_re="$1" bad cache rc=0 out
  bad=$(gofmt -l "$A/swap_agy_block_test.go") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  cache=$(go_cache) || return 1
  out=$(
    source "$PWD/lib/fence.sh" &&
      cd "$PWD/go" &&
      GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
        pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "$run_re" "$A/swap_agy_block_test.go"
  ) 2>&1 || rc=$?
  printf '%s\n' "$out"
  if (( rc == 0 )) && { ! printf '%s\n' "$out" | grep -q -- '^--- PASS: TestC0807AC' || printf '%s\n' "$out" | grep -q -- '^--- SKIP:'; }; then
    echo "expected TestC0807AC pass with no skips" >&2
    rc=1
  fi
  return "$rc"
}

check "AC1: swapAgyBlock in all three specs strips [catalog] and [clis.<cli>].offers (including multiline and line-1 forms) so swapped outputs pass guardutil and negative fixtures fail for real reasons" \
  run_ac '^TestC0807AC1_SwapAgyBlockHandlesCatalogAndOffers$'
check "AC2: swapAgyBlock preserves non-catalog sections byte-for-byte, keeps missing-header and stray review offers guards strict, and leaves f0661/narrowed.spec.luau pins intact" \
  run_ac '^TestC0807AC2_SwapAgyBlockPreservesGuardsAndNarrowedPins$'
check "AC3: c0494/lineup-invariants.spec.luau, c0500/promoted-specs.spec.luau, and unmodified f0661/narrowed.spec.luau pass under ZN_LUAU_SPECS=run" \
  env ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0494/lineup-invariants.spec.luau tests/acceptance/c0500/promoted-specs.spec.luau tests/acceptance/f0661/narrowed.spec.luau

finish