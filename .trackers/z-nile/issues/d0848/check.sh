#!/usr/bin/env bash
# Acceptance checks for d0848. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/d0848 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0848"
FENCE="$PWD/lib/fence.sh"

WORK=""
SUITE_ERR=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

run_suite_once() {
  local unformatted luau_files
  if ! unformatted=$(gofmt -l "$A/withdrawn_hang_test.go" 2>&1); then
    SUITE_ERR="gofmt failed: $unformatted"
    return 0
  fi
  if [[ -n $unformatted ]]; then
    SUITE_ERR="gofmt: $unformatted"
    return 0
  fi
  if luau_files=$(find "$A" -name '*.luau') && [[ -n $luau_files ]]; then
    SUITE_ERR="d0848 acceptance must hold no .luau files: $luau_files"
    return 0
  fi
  if ! mkdir -p "$PWD/.cache"; then
    SUITE_ERR="failed to create $PWD/.cache"
    return 0
  fi
  if ! WORK=$(mktemp -d "$PWD/.cache/d0848-check.XXXXXX"); then
    SUITE_ERR="failed to create scratch directory under $PWD/.cache"
    return 0
  fi
  if ! mkdir -p "$WORK/accept" "$WORK/tmp"; then
    SUITE_ERR="failed to create scratch subdirectories"
    return 0
  fi
  if ! (cd "$PWD/go" && GOTELEMETRY=off GOTOOLCHAIN=local go build -o "$WORK/znlive" ./cmd/znlive) >"$WORK/build.log" 2>&1; then
    SUITE_ERR="go build znlive failed: $(cat "$WORK/build.log")"
    return 0
  fi
  printf 'module d0848accept\n\ngo 1.24\n' >"$WORK/accept/go.mod"
  if ! cp "$A/withdrawn_hang_test.go" "$WORK/accept/withdrawn_hang_test.go"; then
    SUITE_ERR="failed to copy acceptance test"
    return 0
  fi
  (
    source "$FENCE" &&
      cd "$WORK/accept" &&
      D0848_ZNLIVE_BIN="$WORK/znlive" \
        TMPDIR="$WORK/tmp" \
        GOTELEMETRY=off GOTOOLCHAIN=local \
        pickman_signal_jail -- go test -count=1 -v -timeout 120s -run '^TestD0848AC' .
  ) >"$WORK/test.log" 2>&1 || true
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
    echo "d0848 check.sh: test log missing"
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

check "AC1: /api/units, /api/themes, and znlive status respond promptly without blocking while withdrawn git log runs" check_ac TestD0848AC1_RequestsDoNotBlockDuringWithdrawnScan
check "AC2: withdrawn stubs converge after the background scan finishes with unchanged schema and new ETag, and stay cached during a later deletion advance" check_ac TestD0848AC2_WithdrawnStubsConvergeAndPreserveCacheOnAdvance
check "AC3: znlive cancels an in-flight blocked withdrawn scan and exits promptly on SIGINT" check_ac TestD0848AC3_ShutdownCancelsBlockedWithdrawnScan

finish
