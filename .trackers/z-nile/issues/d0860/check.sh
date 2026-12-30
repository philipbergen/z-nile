#!/usr/bin/env bash
# Acceptance checks for d0860. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/d0860 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0860"
FENCE="$PWD/lib/fence.sh"

WORK=""
SUITE_ERR=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

run_suite_once() {
  local unformatted luau_files cache
  if ! unformatted=$(gofmt -l "$A/layer_log_storm_test.go" 2>&1); then
    SUITE_ERR="gofmt failed: $unformatted"
    return 0
  fi
  if [[ -n $unformatted ]]; then
    SUITE_ERR="gofmt: $unformatted"
    return 0
  fi
  if luau_files=$(find "$A" -name '*.luau') && [[ -n $luau_files ]]; then
    SUITE_ERR="d0860 acceptance must hold no .luau files: $luau_files"
    return 0
  fi
  source "$PWD/lib/goenv.sh" || { SUITE_ERR="failed to load goenv.sh"; return 0; }
  cache=$(go_shared_cache "$ZN_ROOT/.cache/go-build") || { SUITE_ERR="failed to resolve go cache"; return 0; }
  if ! mkdir -p "$PWD/.cache"; then
    SUITE_ERR="failed to create $PWD/.cache"
    return 0
  fi
  if ! WORK=$(mktemp -d "$PWD/.cache/d0860-check.XXXXXX"); then
    SUITE_ERR="failed to create scratch directory under $PWD/.cache"
    return 0
  fi
  if ! mkdir -p "$WORK/tmp"; then
    SUITE_ERR="failed to create scratch tmp directory"
    return 0
  fi
  printf '{"Replace":{"%s":"%s"}}\n' "$PWD/go/internal/trackerindex/d0860_layer_log_storm_test.go" "$A/layer_log_storm_test.go" >"$WORK/overlay.json"
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      GOCACHE="$cache" \
        TMPDIR="$WORK/tmp" \
        GOTELEMETRY=off GOTOOLCHAIN=local GOFLAGS=-buildvcs=false \
        ZN_REAL_GIT="${ZN_REAL_GIT:-}" \
        pickman_signal_jail -- go test -count=1 -v -timeout 120s -overlay "$WORK/overlay.json" -run '^TestD0860AC' ./internal/trackerindex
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
    echo "d0860 check.sh: test log missing"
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

check "AC1: layerBuilt runs git log only for active rafts while keeping Links.Branch populated for all branches" check_ac TestD0860AC1_LayerBuiltSkipsNonActiveRaftsAndKeepsBranchLinks
check "AC2: layerBuilt caches by (prevSHA, brSHA) across unrelated RefsSig updates, loose-over-packed layer updates, and origin/main advances" check_ac TestD0860AC2_LayerBuiltCachesByPrevAndBranchSHA
check "AC3: raft transitions between backlog, active, and done update Built without running git log for non-active rafts" check_ac TestD0860AC3_LayerBuiltUpdatesOnRaftLifecycleTransitions

finish
