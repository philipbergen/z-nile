#!/usr/bin/env bash
# Acceptance checks for c0792. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0792 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0792"

FENCE="$PWD/lib/fence.sh"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: c0189 and f0725 acceptance tests accept ./zn or bare zn" bash -c '
  source "$1"
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0792-gotest.XXXXXX") || exit 1
  rc=0
  (cd go && TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s ../tests/acceptance/c0189/hooks_test.go) || rc=$?
  (cd go && TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s ../tests/acceptance/f0725/fixture_test.go ../tests/acceptance/f0725/artifact_test.go) || rc=$?
  rm -rf "$t"
  exit $rc
' _ "$FENCE"

finish
