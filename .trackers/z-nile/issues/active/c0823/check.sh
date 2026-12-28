#!/usr/bin/env bash
# Acceptance checks for c0823. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0823 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0823"
FENCE="$PWD/lib/fence.sh"

ac1() {
  local log rc unformatted
  unformatted=$(gofmt -l "$A/docs_test.go") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0823 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0823-ac1.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0823_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 120s -run '^TestC0823AC1_' "$A/docs_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || [[ $(grep -c -- '^--- PASS: TestC0823AC1_' "$log") -ne 1 ]] || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    cat "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac2() {
  local log rc
  log=$(mktemp "${TMPDIR:-/tmp}/c0823-ac2-go.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0692_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 120s -run '^TestC0692AC1_' "$ZN_ROOT/z-nile/tests/acceptance/c0692/docs_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || [[ $(grep -c -- '^--- PASS: TestC0692AC1_' "$log") -ne 3 ]] || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    cat "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -v -timeout 120s -run '^TestF0598AC6_DocsUpdated$' "$ZN_ROOT/z-nile/tests/acceptance/f0598/wait_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || [[ $(grep -c -- '^--- PASS: TestF0598AC6_DocsUpdated' "$log") -ne 1 ]] || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    cat "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
  ZN_LUAU_SPECS=run lune run tests/run -- \
    tests/acceptance/c0476/agents-md.spec.luau \
    tests/acceptance/c0560/docs.spec.luau \
    tests/acceptance/c0585/docs.spec.luau \
    tests/tooling/rounds-skills.spec.luau \
    tests/tooling/ruling-wording.spec.luau
}

check "AC1: AGENTS.md and z-nile/skills/zz-rules/SKILL.md instruct agents to repeat the exact single-line ./zn approve command in status updates, wait messages, and re-armed log lines" ac1
check "AC2: Existing AGENTS.md and zz-rules promoted and affected tooling doc specs stay green" ac2

finish
