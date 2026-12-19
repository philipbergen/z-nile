#!/usr/bin/env bash
# Acceptance checks for f0703. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0703 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0703"

run_ac() {
  local ac=$1
  ZN_APP_DIR="$PWD/app" node --test --test-name-pattern "^$ac:" "$A/tributary-tiers.test.mjs"
}

check_regressions() {
  node "$PWD/tests/tooling/app-surfaces.node.js" "$PWD/app" "$ZN_ROOT" &&
    node "$PWD/tests/tooling/app-live.node.js" "$PWD/app" &&
    node "$PWD/tests/tooling/app-links.node.js" "$PWD/app" &&
    node "$PWD/tests/tooling/app-md.node.js" "$PWD/app" &&
    ZN_APP_DIR="$PWD/app" node --test "$PWD/tests/acceptance/f0630/colours.test.mjs" &&
    ZN_APP_DIR="$PWD/app" node --test --test-name-pattern "^AC([1-4]|6|7|8|9|10|12):" "$PWD/tests/acceptance/f0630/godview.test.mjs"
}

check "AC1: R.god.TIERS and R.god.classifyTier enforce precedence past > blocked > blocking > current > future and return null for terminal states" run_ac AC1
check "AC2: fixed-width 288px tributary columns never widen with stack count and filtering preserves upstream blocking tier" run_ac AC2
check "AC3: shared tier bands align top-to-bottom across tributaries, same (tier, depth) rows share y, and acyclic edges flow downward" run_ac AC3
check "AC4: same-tributary, same-tier, same-depth tickets stack vertically inside one compact .gv-depth-box with zero nested interactive elements and zero DOM measurement" run_ac AC4
check "AC5: 4-state filters, state data attributes, parallelCount badge, empty state, theme-only CSS tokens, and z-index stacking order remain valid" run_ac AC5
check "AC6: app-live, app-surfaces, app-links, app-md, f0630 colours, and non-overridden f0630 godview ACs pass" check_regressions

finish
