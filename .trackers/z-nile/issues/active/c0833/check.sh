#!/usr/bin/env bash
# Acceptance checks for c0833. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/c0833 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0833"

check "AC1: TestWriteRightAfterShutdown and TestAppKeepsItsPortAcrossRestart use ZN_LIVE_CALL_BUDGET=20" \
  bash -c 'grep -q "ZN_LIVE_CALL_BUDGET=20" go/cmd/znlive/review3_test.go && grep -q "ZN_LIVE_CALL_BUDGET=20" go/cmd/znlive/app_test.go'
check "AC2: livecmd default budget remains 2s and budget_test still uses r.zn" \
  bash -c 'grep -q "return 2 \* time.Second" go/internal/livecmd/client.go && grep -q "r\.zn(r\.dir, \"claims\")" go/cmd/znlive/budget_test.go'

finish
