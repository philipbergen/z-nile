#!/usr/bin/env bash
# Acceptance checks for f0212. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0212 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0212"

check "AC1: shared arena enforces cap 24, mid-map join at safest tile, leave/slot reuse, resizing only on next map, and idle reset" \
  lune run tests/run -- "$A/arena.spec.luau"
check "AC2: winner gets 250 x k total bonus with deterministic tie-break, winner banner text, and top-3 length ranking" \
  lune run tests/run -- "$A/winner.spec.luau"
check "AC3: per-player intent validation/rate limiting (unthrottled boost release), dt clamping, and compact snapshots within E6 budget" \
  lune run tests/run -- "$A/replication.spec.luau"
check "AC4: Option 1 shared-place ArenaSession integrates with Host/Wallet/Snake.Remotes, server/init routes arena, and ArenaHud renders banner/top-3" \
  lune run tests/run -- "$A/adapters.spec.luau"

finish