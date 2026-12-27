#!/usr/bin/env bash
# Acceptance checks for c0806. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0806 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0806"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

run_ac() {
  local name="$1" run_re="$2" bad cache rc=0 out
  bad=$(gofmt -l "$A/agy_config_offers_test.go") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  cache=$(go_cache) || return 1
  out=$(
    source "$PWD/lib/fence.sh" &&
      cd "$PWD/go" &&
      GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
        pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "$run_re" "$A/agy_config_offers_test.go"
  ) 2>&1 || rc=$?
  printf '%s\n' "$out"
  if (( rc == 0 )) && { ! printf '%s\n' "$out" | grep -q -- '^--- PASS: TestC0806AC' || printf '%s\n' "$out" | grep -q -- '^--- SKIP:'; }; then
    echo "expected TestC0806AC pass with no skips" >&2
    rc=1
  fi
  return "$rc"
}

check "AC1: agy-config accepts [clis.agy] with valid optional offers and without offers" \
  run_ac ac1 '^TestC0806AC1_AgyConfigAcceptsOptionalOffers$'
check "AC2: agy-config still rejects missing required ultra key and unknown keys with offers" \
  run_ac ac2 '^TestC0806AC2_AgyConfigRejectsMissingRequiredOrUnknownKey$'
check "AC3: c0494/lineup-invariants.spec.luau and unmodified f0661/narrowed.spec.luau pass under ZN_LUAU_SPECS=run" \
  env ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0494/lineup-invariants.spec.luau tests/acceptance/f0661/narrowed.spec.luau

finish
