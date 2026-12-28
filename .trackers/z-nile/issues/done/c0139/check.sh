#!/usr/bin/env bash
# Acceptance checks for c0139. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0139 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0139"
FENCE="$PWD/lib/fence.sh"

WORK=""
SUITE_ERR=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

run_suite_once() {
  local unformatted luau_files
  if ! unformatted=$(gofmt -l "$A/conflicts_test.go" 2>&1); then
    SUITE_ERR="gofmt failed: $unformatted"
    return 0
  fi
  if [[ -n $unformatted ]]; then
    SUITE_ERR="gofmt: $unformatted"
    return 0
  fi
  if luau_files=$(find "$A" -name '*.luau') && [[ -n $luau_files ]]; then
    SUITE_ERR="c0139 acceptance must hold no .luau files: $luau_files"
    return 0
  fi
  if ! mkdir -p "$PWD/.cache"; then
    SUITE_ERR="failed to create $PWD/.cache"
    return 0
  fi
  if ! WORK=$(mktemp -d "$PWD/.cache/c0139-check.XXXXXX"); then
    SUITE_ERR="failed to create scratch directory under $PWD/.cache"
    return 0
  fi
  if ! mkdir -p "$WORK/tmp"; then
    SUITE_ERR="failed to create $WORK/tmp"
    return 0
  fi
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off TMPDIR="$WORK/tmp" C0139_GO_DIR="$PWD" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run '^TestC0139AC' "$A/conflicts_test.go") >"$WORK/test.log" 2>&1 || true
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
    echo "c0139 check.sh: test log missing"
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

check "AC1: a whole merge conflict (an opener and a later closer at line starts) is recognised, and nothing else is" check_ac TestC0139AC1_MarkerRecognition
check "AC2: a writing ./zn command refuses over unmerged paths, a whole conflict in a working file under a root or a skills folder, an unreadable registry, a broken or redirected checkout, or a failed git read, naming each path (and line) and the recovery, and writes nothing; the conflict-OK commands still run and plain non-git directories skip the guard" check_ac TestC0139AC2_ZnDispatchRefusesConflictsAndAllowsReadOnly
check "AC3: ./zn audit reports a whole conflict in a file under a root or a skills folder as an error conflict-markers naming the path, line and recovery, and skips non-git directories" check_ac TestC0139AC3_AuditReportsCommittedConflictMarkers

finish
