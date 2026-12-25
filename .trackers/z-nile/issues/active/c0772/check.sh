#!/usr/bin/env bash
# Acceptance checks for c0772. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0772 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0772"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 file=$2 want=$3 name log rc unformatted
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0772 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0772-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0772_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 240s -run "$want" "$A/$file") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |\$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac4() {
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/modtest ./internal/cmd/checkdesign)
}

check "AC1: check-design rejects unstripped ^--- PASS: \${var#^} when check.sh passes a \$-anchored ^Test...\$ pattern" gotest 1 c0772_test.go '^TestC0772AC1_RejectsUnstrippedPassAnchor$'
check "AC2: check-design accepts prefix-only patterns, trailing-\$ strips, and commented-out grep lines" gotest 2 c0772_test.go '^TestC0772AC2_AcceptsValidPrefixAndStrippedScripts$'
check "AC3: status prepared refuses an unstripped pass-line anchor and accepts a fixed check.sh" gotest 3 c0772_test.go '^TestC0772AC3_StatusPreparedEnforcesGuard$'
check "AC4: Go formatting, vet, sigguard, and modtest/checkdesign package tests pass" ac4

finish
