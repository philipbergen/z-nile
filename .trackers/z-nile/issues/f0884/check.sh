#!/usr/bin/env bash
# Acceptance checks for f0884. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/f0884 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0884"
FENCE="$PWD/lib/fence.sh"

WORK=""
SUITE_ERR=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

run_suite_once() {
  local unformatted luau_files
  if ! unformatted=$(gofmt -l "$A/f0884_test.go" 2>&1); then
    SUITE_ERR="gofmt failed: $unformatted"
    return 0
  fi
  if [[ -n $unformatted ]]; then
    SUITE_ERR="gofmt: $unformatted"
    return 0
  fi
  if luau_files=$(find "$A" -name '*.luau') && [[ -n $luau_files ]]; then
    SUITE_ERR="f0884 acceptance must hold no .luau files: $luau_files"
    return 0
  fi
  if ! mkdir -p "$PWD/.cache"; then
    SUITE_ERR="failed to create $PWD/.cache"
    return 0
  fi
  if ! WORK=$(mktemp -d "$PWD/.cache/f0884-check.XXXXXX"); then
    SUITE_ERR="failed to create scratch directory under $PWD/.cache"
    return 0
  fi
  if ! mkdir -p "$WORK/accept" "$WORK/tmp"; then
    SUITE_ERR="failed to create scratch subdirectories"
    return 0
  fi
  printf 'module znile\n\ngo 1.24\n' >"$WORK/accept/go.mod"
  if ! ln -s "$ZN_ROOT/z-nile/go/internal" "$WORK/accept/internal"; then
    SUITE_ERR="failed to link internal package tree"
    return 0
  fi
  if ! cp "$A/f0884_test.go" "$WORK/accept/f0884_test.go"; then
    SUITE_ERR="failed to copy acceptance test"
    return 0
  fi
  (
    source "$FENCE" &&
      cd "$WORK/accept" &&
      TMPDIR="$WORK/tmp" \
        GOTELEMETRY=off GOTOOLCHAIN=local \
        pickman_signal_jail -- go test -race -count=1 -v -timeout 120s -run '^TestF0884AC' .
  ) >"$WORK/test.log" 2>&1 || true
}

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
    echo "f0884 check.sh: test log missing"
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

check_go_hygiene() {
  local unformatted
  unformatted=$(gofmt -l "$PWD/go/internal/trackerindex" "$PWD/go/internal/livecmd") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      GOTELEMETRY=off GOTOOLCHAIN=local go vet ./internal/trackerindex ./internal/livecmd &&
      GOTELEMETRY=off GOTOOLCHAIN=local pickman_signal_jail -- go test -race -count=1 -timeout 120s ./internal/trackerindex ./internal/livecmd
  )
}

check "AC1: atomic disk snapshot persists inside <liveDir> with zero repo writes, hydrates snapPtr on cold restart to serve all six GET routes as stale in <100ms, and converges to fresh via one coalesced background refresh" check_ac TestF0884AC1_AtomicPersistAndColdRestartHydratesStale
check "AC2: corrupt, truncated, schema-mismatched, and symlinked snapshot files fail closed, are discarded without touching symlink targets, and fall back to X-Zn-Index-State: absent plus background rebuild" check_ac TestF0884AC2_FailClosedDiscardsCorruptTruncatedMismatchedAndSymlinked
check "AC3: znlive serve persists the warm snapshot under <liveDir>, hydrates immediately on cold restart without returning absent, and reports disk snapshot counters in znlive status" check_ac TestF0884AC3_ZnliveServeColdRestartPersistsAndHydrates
check "AC4: gofmt, go vet, and go test -race pass on internal/trackerindex and internal/livecmd" check_go_hygiene

finish
