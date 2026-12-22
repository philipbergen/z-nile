#!/usr/bin/env bash
# Acceptance checks for c0713. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0713 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0713"
FENCE="$PWD/lib/fence.sh"
DOCS_TEST="$PWD/tests/acceptance/c0692/docs_test.go"

gotest() {
  local n=$1 log rc unformatted
  shift
  unformatted=$(gofmt -l "$A/negation_test.go") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0713 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0713-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0713_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 120s "$@") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || [[ $(grep -c -- "^--- PASS: TestC0713AC${n}_" "$log") -ne 1 ]] || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    cat "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac3() {
  local log rc unformatted
  unformatted=$(gofmt -l "$DOCS_TEST") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0713-ac3.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0692_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 120s -run '^TestC0692AC1_' "$DOCS_TEST") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || [[ $(grep -c -- '^--- PASS: TestC0692AC1_' "$log") -ne 3 ]] || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    cat "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: TestC0692AC1_AgentsMdParagraph rejects removed, inverted, or unnegated prohibited instructions in AGENTS.md" gotest 1 -run '^TestC0713AC1_' "$A/negation_test.go"
check "AC2: TestC0692AC1_ZzRulesSection rejects removed, inverted, or unnegated prohibited instructions in zz-rules/SKILL.md" gotest 2 -run '^TestC0713AC2_' "$A/negation_test.go"
check "AC3: z-nile/tests/acceptance/c0692/docs_test.go is gofmt-clean and keeps 3 passing TestC0692AC1_* tests on the real repository" ac3

finish