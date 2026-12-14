#!/usr/bin/env bash
# Acceptance checks for c0596. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0596 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0596"

# f0578's specs are promoted: `zn find` prints the folder of its (done) item, which holds no acceptance folder, so they are at tests/acceptance/f0578.
F="$PWD/tests/acceptance/f0578"

# The eight cases that failed on main once f0579 and f0580 added surfaces, then the regression guards, then the mutants of the
# rewritten cases (acceptance/mutants.mjs: each rewritten case fails on the wrong build it targets).
f0578_counts() {
  local app="$PWD/app"
  lune run tests/run -- tests/tooling/f0578-counts.spec.luau || return 1
  ZN_APP_DIR="$app" node --test --test-name-pattern "^AC(1|2|11):" "$F/surfaces.test.mjs" || return 1
  ZN_APP_DIR="$app" node --test --test-name-pattern "^AC(3|4|5|6|7):" "$F/live-table.test.mjs" || return 1
  ZN_APP_DIR="$app" node --test --test-name-pattern "^AC(8|9|12|13):" "$F/gate-checks.test.mjs" || return 1
  ZN_APP_DIR="$app" node --test "$PWD"/tests/acceptance/f0579/*.test.mjs "$PWD"/tests/acceptance/f0580/*.test.mjs || return 1
  local g
  for g in page live gate; do
    ZN_APP_DIR="$app" F0578_SPECS="$F" node "$A/mutants.mjs" "$g" || return 1
  done
}

check "AC1: tests/tooling/f0578-counts.spec.luau: f0578's specs count surfaces from the page's registry and live.js's table, and the eight cases pass on the app, with f0579's and f0580's specs and the mutants of each rewritten case" \
  f0578_counts

finish
