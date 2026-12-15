#!/usr/bin/env bash
# Acceptance checks for c0631. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0631 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0631"

run_current_repo_suites() {
  local app="$PWD/app"
  local f578="$PWD/tests/acceptance/f0578"
  ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/f0481/live-page-notify.spec.luau tests/tooling/f0578-counts.spec.luau || return 1
  node tests/acceptance/f0483/setup-ui.node.js "$app" || return 1
  ZN_APP_DIR="$app" node --test "$f578/surfaces.test.mjs" "$f578/live-table.test.mjs" "$f578/gate-checks.test.mjs" || return 1
  ZN_APP_DIR="$app" ZN_REPO_ROOT="$ZN_ROOT" node --test "$PWD"/tests/acceptance/f0579/*.test.mjs "$PWD"/tests/acceptance/f0580/*.test.mjs || return 1
  ZN_APP_DIR="$app" node --test "$PWD/tests/acceptance/f0588/list.test.mjs" || return 1
  local g
  for g in page live gate; do
    ZN_APP_DIR="$app" F0578_SPECS="$f578" node "$PWD/tests/acceptance/c0596/mutants.mjs" "$g" || return 1
  done
}

run_app_gate_node() {
  node tests/tooling/app-surfaces.node.js app "$ZN_ROOT" &&
    node tests/tooling/app-live.node.js app &&
    node tests/tooling/app-links.node.js app &&
    node tests/tooling/app-md.node.js app &&
    node tests/acceptance/f0483/setup-ui.node.js app
}

check "AC1: all 14 narrowed promoted specs pass whole-file @tests/lib/pin checks (killing pin.joined and pin.without mutants) with zero undeclared promoted-spec edits, untouched z-nile/app, and matching done check.sh digests" \
  lune run tests/run -- "$A/overrides-pinned.spec.luau"
check "AC2: all 14 narrowed promoted specs pass against a synthetic single-screen God View app (no #rail, no 12 NAV buttons, no legacy routes, zero owner: null) while negative mutants for kept invariants fail red" \
  lune run tests/run -- "$A/godview-compat.spec.luau"
check "AC3: all narrowed promoted specs (f0481, f0483, f0578, f0579, f0580, f0588, c0596) and f0578-counts.spec.luau pass on the current repository" \
  run_current_repo_suites
check "AC4: the gate app page node checks (app-surfaces, app-live, app-links, app-md, f0483 setup-ui) pass on the current repository" \
  run_app_gate_node

finish
