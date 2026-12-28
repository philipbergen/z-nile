#!/usr/bin/env bash
# Acceptance checks for f0819. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `zn done`, promoted to z-nile/tests/acceptance/f0819 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0819"
FENCE="$PWD/lib/fence.sh"

accept() {
  local t rc=0
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "f0819's acceptance folder holds a .luau file: z-nile work is Go only" >&2
    return 1
  }
  [[ -z $(gofmt -l "$A/dream_since_test.go") ]] || {
    echo "gofmt -l is not empty for $A/dream_since_test.go" >&2
    return 1
  }
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/f0819-gotest.XXXXXX") || return 1
  (source "$FENCE" && ZN_ROOT="$(dirname "$PWD")" && export ZN_ROOT && cd go && TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s -v "$@") || rc=$?
  rm -rf "$t"
  return $rc
}

check "AC1: zn dream --since accepts positive integers with d/w/m/q/y up to 106751d and writes Window (<days>d)" \
  accept "$A/dream_since_test.go" -run '^TestF0819AC1ValidRanges$'
check "AC2: zn dream --since rejects empty/zero/signed/whitespace/malformed/unknown/uppercase/compound/fractional/overflow values with exit 2 and no report" \
  accept "$A/dream_since_test.go" -run '^TestF0819AC2RejectsInvalidAndOverflow$'
check "AC3: zn dream usage output and zz-rules/SKILL.md dream row document <N><d|w|m|q|y> instead of 1d|7d" \
  accept "$A/dream_since_test.go" -run '^TestF0819AC3UsageAndDocs$'

finish
