#!/usr/bin/env bash
# Acceptance checks for d0634. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0634 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0634"

check "AC1: stateutil refuses os.Executable() autostart in go test and rejects .test ZN_LIVE_BIN" \
  lune run tests/run -- "$A/stateutil-autostart.spec.luau"
check "AC2: livecmd.autostart refuses os.Executable() in go test, honors non-.test ZN_LIVE_BIN, and preserves production znlive autostart" \
  lune run tests/run -- "$A/livecmd-autostart.spec.luau"
check "AC3: ./zn reap (Luau and Go) reaps orphaned go-build*/*.test binaries and spares live/young/non-go-build/out-of-scope processes" \
  lune run tests/run -- "$A/reap-gotest.spec.luau"
check "AC4: zn, z-nile/check.sh, and z-nile/lib/fence.sh prefer real Mach-O git ahead of /usr/bin/git on Darwin" \
  lune run tests/run -- "$A/shell-gitpath.spec.luau"
check "AC5: dispatcher.luau and Go internal/cmd/dispatch set ZN_REAL_GIT and step PATH to real Mach-O git on Darwin" \
  lune run tests/run -- "$A/dispatch-gitpath.spec.luau"
check "AC6: Go gitx, host, gittest, and helpers prefer real Mach-O git ahead of /usr/bin/git on Darwin" \
  lune run tests/run -- "$A/go-gitpath.spec.luau"

finish
