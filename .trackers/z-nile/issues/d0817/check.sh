#!/usr/bin/env bash
# Acceptance checks for d0817. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0817 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0817"
FENCE="$PWD/lib/fence.sh"

run_ac_test() {
  local name=$1 log rc=0 unformatted tmp_base
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  if [[ -n ${TMPDIR:-} ]]; then
    tmp_base="$TMPDIR"
  else
    tmp_base="$PWD/.cache/.tmp"
    mkdir -p "$tmp_base" || return 1
  fi
  log=$(mktemp "$tmp_base/d0817-ac.XXXXXX") || return 1
  if ! (
    source "$FENCE" &&
      cd "$PWD/go" &&
      export GOTELEMETRY=off GOTOOLCHAIN=local D0817_REPO_TOP="$ZN_ROOT" &&
      pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "^${name}$" "$A/d0817_test.go"
  ) >"$log" 2>&1; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  if ! grep -qE -- "^--- PASS: ${name} \(" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rc=1
  fi
  rm -f "$log"
  return $rc
}

ac4() {
  local unformatted
  stylua --check tests/tooling/repo-fence.spec.luau tests/lib/fence.luau || return 1
  selene --quiet tests/tooling/repo-fence.spec.luau tests/lib/fence.luau || return 1
  unformatted=$(gofmt -l "$PWD/go/internal/testpool") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      export GOTELEMETRY=off GOTOOLCHAIN=local &&
      pickman_signal_jail -- go vet ./internal/testpool &&
      pickman_signal_jail -- go test -count=1 -timeout 180s ./internal/testpool
  )
}

check "AC1: repo-fence.spec.luau honors validated PICKMAN_TEST_SCRATCH_BASE and rejects hardcoded /Volumes/zn-scratch/tmp or mismatched bases" run_ac_test TestD0817AC1_RepoFenceHonorsScratchBase
check "AC2: fence.luau unsets ZN_SCRATCH_DIR and spoofed PICKMAN_TEST_SCRATCH_BASE, exports PICKMAN_TEST_SCRATCH_BASE only for external scratch, and guards pooled znlive" run_ac_test TestD0817AC2_FenceLuauExportsScratchBase
check "AC3: testpool strips ZN_SCRATCH_DIR and spoofed PICKMAN_TEST_SCRATCH_BASE and emits PICKMAN_TEST_SCRATCH_BASE only when ScratchDir is set" run_ac_test TestD0817AC3_TestpoolSanitizesScratchBase
check "AC4: repo-fence.spec.luau, fence.luau, and internal/testpool pass stylua, selene, gofmt, go vet, and go test under pickman_signal_jail" ac4

finish
