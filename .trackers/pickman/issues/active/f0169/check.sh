#!/usr/bin/env bash
# Acceptance checks for f0169. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0169 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0169"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: Live.plan and Live.project set PaidPlay = 'live', PlayProductId and ContinueProductId on production places, fail closed on invalid/duplicate/Beta-matching ids, and skip cleanly when unconfigured" lune run tests/run -- "$A/live.spec.luau"
check "AC2: Beta.plan stays in test mode with no PaidPlay or product-id attributes" lune run tests/run -- "$A/live.spec.luau"
check "AC3: tests/runtime/live/paid-play.luau returns PASS when PaidPlay is live, product ids are valid and distinct, remotes exist and Receipts (ProcessReceipt) is installed, and fails otherwise" lune run tests/run -- "$A/runtime.spec.luau"
check "AC4: .github/workflows/deploy-live.yml is manual-only (workflow_dispatch), passes ROBLOX_LIVE_* variables, runs scripts/deploy-live and scripts/runtime-test-live, and deploy.yml stays Beta-only" lune run tests/run -- "$A/workflow.spec.luau"
check "AC5: existing Beta publish specs (c0064) still pass" lune run tests/run -- tests/acceptance/c0064/plan.spec.luau tests/acceptance/c0064/project.spec.luau tests/acceptance/c0064/workflow.spec.luau

finish
