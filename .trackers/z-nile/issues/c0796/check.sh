#!/usr/bin/env bash
# Acceptance checks for c0796. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
REPO="$(git -C "$HERE" rev-parse --show-toplevel)"
source "$REPO/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0796 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0796"

check "AC1: no duplicate issue or raft slugs across project roots" bash -euo pipefail -c '
  A="$1"
  REPO="$2"
  unformatted="$(gofmt -l "$A/slugs_unique_test.go")"
  [[ -z "$unformatted" ]] || { echo "gofmt needed: $unformatted" >&2; exit 1; }
  ZN_REPO_ROOT="$REPO" go test -v "$A/slugs_unique_test.go"
' _ "$A" "$REPO"

finish