#!/usr/bin/env bash
# Acceptance checks for c0665. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/c0665 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0665"

accept() {
  local pat="$1" t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0665-gotest.XXXXXX") || return 1
  (
    cd go &&
      TMPDIR="$t" GOTELEMETRY=off C0665_TOP="$ZN_ROOT" C0665_ACCEPT_DIR="$A" \
        go test -count=1 -timeout 120s -v -run "$pat" "$A/overpin_test.go"
  ) || rc=$?
  rm -rf "$t"
  return $rc
}

hygiene() {
  accept '^TestAC3_' || return 1
  (
    cd go || exit 1
    local pkgs=(./internal/cmd/checkdesign ./internal/goaffected ./internal/modtest)
    [[ -z $(gofmt -l internal/cmd/checkdesign/overpin_docs_test.go internal/goaffected/goaffected.go) ]] || {
      echo "gofmt -l is not empty" >&2
      exit 1
    }
    GOTELEMETRY=off go vet "${pkgs[@]}" && GOTELEMETRY=off go test -count=1 -timeout 120s "${pkgs[@]}"
  )
}

check "AC1: z-design section 4 states the anti-overpinning, black-box acceptance cap, and stub-fixture sanity check rules" \
  accept '^TestAC1_'
check "AC2: zz-review Design mode flags over-pinning adjacent surface as high and checks stub-fixture and black-box rules" \
  accept '^TestAC2_'
check "AC3: overpin_docs_test.go exists, goaffected watches both skills for checkdesign, acceptance has no .luau, and Go checks pass" \
  hygiene

finish
