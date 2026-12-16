#!/usr/bin/env bash
# Acceptance checks for c0613. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0613 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0613"

check "AC1: check.sh --affected writes atomic proof receipts and reuses/invalidates cleanly" lune run tests/run -- "$A/gate-proof-cache.spec.luau"
check "AC2: zn check and zn finish reuse and record proof receipts cleanly" lune run tests/run -- "$A/check-and-finish-reuse.spec.luau"
check "AC3: zn done reuses proof receipts with fast done/ and promoted validation" lune run tests/run -- "$A/done-proof-reuse.spec.luau"
check "AC4: Go proofcache matches Luau SHA-256 keys and passes Go verification" lune run tests/run -- "$A/go-parity.spec.luau"
check "AC5: guards, allowlists, watch files, and skills document proof receipts" lune run tests/run -- "$A/guards-and-docs.spec.luau"

finish
