#!/usr/bin/env bash
# Acceptance checks for c0447. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0447 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0447"

run_parity() {
  cd "$ZN_ROOT" && lune run z-nile/go-parity
}

run_go_cmd_tests() {
  local out
  out=$(cd "$ZN_ROOT" && (cd z-nile/go && GOCACHE="$ZN_ROOT/.cache/go-build" go test -v -count=1 -run '^TestNativeGoCommands$' ./cmd/zn)) || return 1
  printf '%s\n' "$out" | grep -q -- '--- PASS: TestNativeGoCommands'
}

check "AC1: reach-check passes on the repo and catches missing helper-string, game-spec, game-@scripts, done-tracker, transitive, open-tracker, runtime-load and dual-command errors" \
  lune run tests/run -- "$A/reach-check.spec.luau"
check "AC2: ./zn go-status prints commands (Luau/Go), engine Luau lines, per-tree spec reach counts and naming helpers" \
  lune run tests/run -- "$A/go-status.spec.luau"
check "AC3: both-form parity harness switches via ZN_GO_BIN, lists clean specs, refuses engine-Luau specs, detects Go divergence and bypasses spec cache" \
  lune run tests/run -- "$A/go-parity.spec.luau"
check "AC4: go-parity passes end-to-end on both Luau and the built Go zn binary for all fast-tier bothFormSpecs" \
  run_parity
check "AC5: gate wiring, Go command registry, migration plan and skill rules are in place" \
  lune run tests/run -- "$A/docs-and-gate.spec.luau"
check "AC6: Go cmd/zn unit tests pass" \
  run_go_cmd_tests
check "AC7: narrowed promoted specs match their whole-file pins and fast c0460/requires passes" \
  lune run tests/run -- "$A/overrides.spec.luau" tests/acceptance/c0460/requires.spec.luau
check "AC8: tooling architecture and scanning-loop meta specs pass" \
  lune run tests/run -- tests/meta/architecture.spec.luau tests/meta/scanning-loops.spec.luau

finish
