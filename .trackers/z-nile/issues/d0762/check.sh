#!/usr/bin/env bash
# Acceptance checks for d0762. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0762 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0762"
FENCE="$PWD/lib/fence.sh"

run_ac_test() {
  local want=$1 log rc=0 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/d0762-ac.XXXXXX") || return 1
  if ! (
    cd "$PWD/go" &&
      export GOTELEMETRY=off D0762_TOP="$ZN_ROOT" &&
      source "$FENCE" &&
      pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "$want" "$A/pool_dir_test.go"
  ) >"$log" 2>&1; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  if ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rc=1
  fi
  rm -f "$log"
  return $rc
}

ac4() {
  local unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "d0762's acceptance holds Luau"; return 1; }
  bash -n "$FENCE" || return 1
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      export GOTELEMETRY=off &&
      pickman_signal_jail -- go test -count=1 -timeout 180s ./internal/znguards/repoguards ./internal/testpool ./internal/livecmd ./internal/modtest
  )
}

check "AC1: pickman_signal_jail passes --dir <main>/.cache/live and ZN_LIVE_ROOT=<main> to znlive pool-status and pool-exec when ZN_LIVE_DIR is unset from inside .cache/ behind a .cache/.git sentinel (main checkout and linked worktree), preserves explicit ZN_LIVE_DIR, omits --dir when resolved main is empty, and stays clean under set -u" run_ac_test '^TestD0762AC1_'
check "AC2: existing pool_eligible refusal guards (pool-off, live-off, spec-fence, test-fence, and checkout_root under .cache/) remain unchanged and fall back fail-closed without calling znlive" run_ac_test '^TestD0762AC2_'
check "AC3: real znlive pool-status --autostart --dir <main>/.cache/live with ZN_LIVE_ROOT=<main> resolves past a .cache/.git sentinel and still refuses the spec-fence marker as the default state dir" run_ac_test '^TestD0762AC3_'
check "AC4: acceptance holds Go only (gofmt clean, no .luau), z-nile/lib/fence.sh passes bash -n, and repoguards (incl. cachepaths.luau and signal-jail), testpool, livecmd, and modtest pass go test -count=1" ac4

finish