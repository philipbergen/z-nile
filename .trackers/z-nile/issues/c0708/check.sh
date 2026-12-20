#!/usr/bin/env bash
# Acceptance checks for c0708. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0708 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0708"

check "AC1: sectionBody in z-nile/tests/tooling/headless-autonomy.spec.luau anchors to full heading lines (inline cross-reference before heading passes, inline-only occurrence fails as missing heading, and empty section does not bleed into the next section)" \
  env ZN_LUAU_SPECS=run lune run tests/run -- "$A/section-anchor.spec.luau"
check "AC2: z-nile/tests/tooling/headless-autonomy.spec.luau passes on the repository skill files" \
  env ZN_LUAU_SPECS=run lune run tests/run -- tests/tooling/headless-autonomy.spec.luau

finish