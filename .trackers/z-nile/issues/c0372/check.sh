#!/usr/bin/env bash
# Acceptance checks for c0372. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0372 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0372"
FENCE="$PWD/lib/fence.sh"

WORK=""
SUITE_ERR=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

run_suite_once() {
  local unformatted luau_files
  if ! unformatted=$(gofmt -l "$A/nomenclature_test.go" 2>&1); then
    SUITE_ERR="gofmt failed: $unformatted"
    return 0
  fi
  if [[ -n $unformatted ]]; then
    SUITE_ERR="gofmt: $unformatted"
    return 0
  fi
  if luau_files=$(find "$A" -name '*.luau') && [[ -n $luau_files ]]; then
    SUITE_ERR="c0372 acceptance must hold no .luau files: $luau_files"
    return 0
  fi
  if ! mkdir -p "$PWD/.cache"; then
    SUITE_ERR="failed to create $PWD/.cache"
    return 0
  fi
  if ! WORK=$(mktemp -d "$PWD/.cache/c0372-check.XXXXXX"); then
    SUITE_ERR="failed to create scratch directory under $PWD/.cache"
    return 0
  fi
  if ! mkdir -p "$WORK/tmp"; then
    SUITE_ERR="failed to create $WORK/tmp"
    return 0
  fi
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off TMPDIR="$WORK/tmp" C0372_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run '^TestC0372AC' "$A/nomenclature_test.go") >"$WORK/test.log" 2>&1 || true
}

# Run once in the parent shell (never inside ac.sh's command-substitution subshell) so WORK is shared and EXIT trap cleans it up.
if [[ -z ${AC_LIST:-} ]]; then
  run_suite_once
fi

check_ac() {
  local test_name=$1
  if [[ -n $SUITE_ERR ]]; then
    echo "$SUITE_ERR"
    return 1
  fi
  if [[ -z $WORK || ! -f $WORK/test.log ]]; then
    echo "c0372 check.sh: test log missing"
    return 1
  fi
  if grep -qE -- "^--- PASS: ${test_name}( |$)" "$WORK/test.log" && ! grep -qE -- "^--- (FAIL|SKIP): ${test_name}( |$)" "$WORK/test.log"; then
    return 0
  fi
  awk -v t="$test_name" '
    $0 ~ ("^=== (RUN|CONT) +" t "$") { show=1 }
    show { print }
    $0 ~ ("^--- (PASS|FAIL|SKIP): +" t " ") { show=0 }
  ' "$WORK/test.log"
  if ! grep -q -- "$test_name" "$WORK/test.log"; then
    cat "$WORK/test.log"
  fi
  return 1
}

check "AC1: zz-rules defines land and merge and renames Landing a change to Merging a change" check_ac TestC0372AC1_ZzRulesDefinitions
check "AC2: AGENTS.md, SETUP.md, README, check.sh, templates, live.js, and z-nile skills use ./zn publish and reserve land for implementation merges" check_ac TestC0372AC2_DocsAndSkillsTerminology
check "AC3: ./zn publish is registered and documented while ./zn land stays a compatibility alias naming publish" check_ac TestC0372AC3_CliUsageAndAlias
check "AC4: capture publish and legacy land alias succeed with merged wording and missing stage says publish" check_ac TestC0372AC4_CapturePublishAndLegacyAlias
check "AC5: the 10 c0372-owned porttest and c0594 golden files match byte-for-byte with updated publish and merged wording" check_ac TestC0372AC5_GoldenParity

finish