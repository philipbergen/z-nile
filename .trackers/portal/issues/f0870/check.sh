#!/usr/bin/env bash
# Acceptance checks for f0870. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/f0870 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0870"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: Live.plan, Live.attributes, and Live.project set PaidPlay='live', Pickman product IDs, and 0 for other titles, fail closed without leaking the API key, and skip when unconfigured" lune run tests/run -- "$A/live-plan.spec.luau"
check "AC2: Live.deploy builds all targets before publishing, cleans up tmp, writes GITHUB_OUTPUT, and Live.runtime runs tests/runtime/live for the requested place" lune run tests/run -- "$A/live-drivers.spec.luau"
check "AC3: tests/runtime/live/paid-play.luau returns PASS on live-wired Portal and Games servers and fails on any broken live paid-play condition" lune run tests/run -- "$A/runtime.spec.luau"
check "AC4: .github/workflows/deploy-live.yml is manual-only from portal/ with ROBLOX_LIVE_* vars and deploy.yml stays Beta-only" lune run tests/run -- "$A/workflow.spec.luau"
check "AC5: existing Beta publish specs (c0210/plan, c0210/workflow, c0829/deploy-if) pass unchanged" lune run tests/run -- tests/acceptance/c0210/plan.spec.luau tests/acceptance/c0210/workflow.spec.luau tests/acceptance/c0829/deploy-if.spec.luau

finish
