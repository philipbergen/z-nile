#!/usr/bin/env bash
# Acceptance checks for f0446. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0446 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0446"

check "AC1: zn stats reports base totals, cache_hit_pct, cost_per_landed_line, list-price dollars, and all slices without rafts" lune run tests/run -- "$A/stats-measures.spec.luau"
check "AC2: zn stats reports three-kind rework apart and summed, lifecycle durations, wait split, and quality shares" lune run tests/run -- "$A/stats-rework-lifecycle.spec.luau"
check "AC3: zn stats saves, lists, opens, and deletes named views and fails closed on invalid queries" lune run tests/run -- "$A/stats-views-cli.spec.luau"
check "AC4: Go /api/stats and /api/stats/views tests and live.js live SSE chart refresh pass" lune run tests/run -- "$A/stats-web-live.spec.luau"

finish
