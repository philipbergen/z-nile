#!/usr/bin/env bash
# Acceptance checks for c0569. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0569 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0569"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: Receipts.start keeps one install (returning true first, false after) and adds each later caller's granted/closed handlers (deduped by function identity), fanning out in registration order with presence check, entry snapshot, and task.spawn isolation" lune run tests/run -- "$A/receipts.spec.luau"
check "AC2: arcade/architecture.md documents multi-caller Receipts.start handler registration while keeping every-place install and PaidPlay as a leaf" lune run tests/run -- "$A/docs.spec.luau"
check "AC3: existing arcade paid-play, place, docs, and meta architecture/home specs stay green" lune run tests/run -- tests/meta/architecture.spec.luau tests/meta/home.spec.luau tests/acceptance/f0201/receipts.spec.luau tests/acceptance/f0201/wallet.spec.luau tests/acceptance/f0201/place.spec.luau tests/acceptance/f0395/docs.spec.luau tests/place/wallet-order.spec.luau tests/unit/PaidPlay/paidplay.spec.luau

finish
