#!/usr/bin/env bash
# Acceptance checks for f0819. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0819 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0819"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
run_dream_since() {
  local rc=0
  (cd "$A" && gofmt -l . | grep -q . && { echo "gofmt needed" >&2; exit 1; } || true)
  (cd "$A" && GOCACHE="${ZN_ROOT:-$PWD/..}/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go test -count=1 -v "$A/dream_since_test.go") || rc=$?
  return "$rc"
}

check "AC1: zn dream --since accepts positive integers with d/w/m/q/y, rejects invalid values, and documents the format" run_dream_since

finish
