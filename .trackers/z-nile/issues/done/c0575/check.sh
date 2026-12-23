#!/usr/bin/env bash
# Acceptance checks for c0575. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0575 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0575"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local pat=$1 unformatted log rc
  unformatted=$(gofmt -l "$A") && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  log=$(mktemp "${TMPDIR:-/tmp}/c0575-go.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off ZN_ROOT="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "$pat" "$A/fixtures_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: " "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    cat "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

run_suites() {
  local work log rc
  # 1. Five updated f0465 Luau specs + spec-isolation + architecture meta spec
  lune run tests/run -- \
    tests/acceptance/f0465/rework-code.spec.luau \
    tests/acceptance/f0465/rework-design-idea.spec.luau \
    tests/acceptance/f0465/pre-code-ready.spec.luau \
    tests/acceptance/f0465/pre-code-work.spec.luau \
    tests/acceptance/f0465/rework-guards.spec.luau \
    tests/acceptance/c0049/spec-isolation.spec.luau \
    tests/meta/architecture.spec.luau || return 1

  # 2. Five Go acceptance suites (c0594 approve goldens, f0512, f0618, f0690, f0709) in the signal jail
  mkdir -p "$PWD/.cache" || return 1
  work=$(mktemp -d "$PWD/.cache/c0575-suites.XXXXXX") || return 1
  log="$work/go.log"
  rc=0
  (
    source "$FENCE"
    set -euo pipefail
    export GOTELEMETRY=off
    cd "$PWD/go"
    pickman_signal_jail -- go test -count=1 -timeout 600s -run '^TestPortGolden/approve/' ./internal/porttest
    pickman_signal_jail -- go test -count=1 -timeout 600s -run '^TestAC3_ApproveAutoLandAndFallbacks$' "$ZN_ROOT/z-nile/tests/acceptance/f0512/approve_autoland_test.go"
    cp -R "$PWD" "$work/go"
    cp "$ZN_ROOT/z-nile/tests/acceptance/f0618/porttest_helpers_test.go" "$work/go/internal/porttest/f0618_porttest_helpers_test.go"
    cp "$ZN_ROOT/z-nile/tests/acceptance/f0618/ac3_approve_test.go" "$work/go/internal/porttest/f0618_ac3_approve_test.go"
    (cd "$work/go" && F0618_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -timeout 600s -run '^TestF0618AC3_' ./internal/porttest)
    F0690_GO_DIR="$PWD" pickman_signal_jail -- go test -count=1 -timeout 600s -run '^TestF0690' "$ZN_ROOT/z-nile/tests/acceptance/f0690/distributed_test.go"
    F0709_GO_DIR="$PWD" pickman_signal_jail -- go test -count=1 -timeout 600s -run '^TestF0709' "$ZN_ROOT/z-nile/tests/acceptance/f0709/batch_test.go"
  ) >"$log" 2>&1 || rc=$?
  if ((rc != 0)); then
    tail -n 100 "$log"
  fi
  rm -rf -- "${work:?}"
  return "$rc"
}

check "AC1: all 10 surviving promoted approve specs carry valid explainer.html fixtures, open/xdg-open stubs, y terminal input, and zero @znile/engine requires, and deleted f0399/land.spec.luau stays absent" \
  run_go_ac '^TestAC1_AllTenSpecsCarryExplainerOpenersAndTTYInput$'
check "AC2: only the 10 owned specs, mandatory c0594 lockstep twins, tracker files, and lessons change against origin/main, zero promoted specs are deleted, and all 4 c0594 twin pairs stay byte-identical" \
  run_go_ac '^TestAC2_ScopeAndLockstepTwins$'
check "AC3: all 10 updated promoted approve specs (5 f0465 Luau + c0594/approve, f0512, f0618, f0690, f0709 Go), spec-isolation, and architecture meta spec pass on the current codebase" \
  run_suites

finish
