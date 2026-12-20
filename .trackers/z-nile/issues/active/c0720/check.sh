#!/usr/bin/env bash
# Acceptance checks for c0720. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0720 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0720"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 file=$2 want=$3 log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0720 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0720-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0720_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/$file") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac5() {
  gotest 5 hygiene_test.go '^TestC0720AC5_' || return 1
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/modtest ./internal/goaffected ./internal/watchmap ./internal/web ./internal/cmd/preflight ./internal/cmd/finish ./internal/cmd/deliveryutil ./internal/cmd/check ./internal/proofcache)
}

pin_overridden_specs() {
  python3 -B "$A/pin_overrides.py" "$ZN_ROOT" "$PWD"
}

ac6() {
  pin_overridden_specs || return 1
  ZN_LUAU_SPECS=run lune run tests/run -- \
    tests/acceptance/c0581/docs.spec.luau \
    tests/acceptance/c0581/suspend.spec.luau \
    tests/acceptance/c0581/runner-suspended.spec.luau \
    tests/acceptance/d0603/gate-wiring.spec.luau \
    tests/acceptance/c0613/check-and-finish-reuse.spec.luau \
    tests/tooling/gate-engine-guards.spec.luau \
    tests/acceptance/c0460/skills-text.spec.luau \
    tests/acceptance/c0493/select-isolation.spec.luau \
    tests/acceptance/c0493/promote-isolation.spec.luau \
    tests/acceptance/c0523/worktree-focus-check.spec.luau \
    tests/acceptance/c0524/gate-and-hooks.spec.luau \
    tests/acceptance/c0193/tree.spec.luau || return 1
  (cd "$ZN_ROOT" && bash z-nile/check.sh --affected)
}

check "AC1: zz-test and z-design require Go acceptance tests for new/redesigned z-nile issues while keeping Roblox projects on Luau and noting EasyNote" gotest 1 docs_and_scope_test.go '^TestC0720AC1_'
check "AC2: native Go guard package covers all six suites, rejects planted violations, and passes with zero Lune invocations" gotest 2 go_guards_test.go '^TestC0720AC2_'
check "AC3: core z-nile gate callers and suspend.GUARDS execute Go guards with zero Lune calls for the six ported specs" gotest 3 gate_wiring_test.go '^TestC0720AC3_'
check "AC4: goaffected selects the leaf repoguards package for guard-watched paths without exploding into cmd/zn or porttest" gotest 4 gate_wiring_test.go '^TestC0720AC4_'
check "AC5: Go hygiene checks (incl. finish, watchmap, web) pass and Roblox project Luau test trees remain unmodified" ac5
check "AC6: overridden (pinned), skill-doc, and related guard specs pass under ZN_LUAU_SPECS=run and z-nile/check.sh --affected passes" ac6

finish
