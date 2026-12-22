#!/usr/bin/env bash
# Acceptance checks for d0739. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0739 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0739"
FENCE="$PWD/lib/fence.sh"

run_ac_test() {
  local name="$1"
  local bin log
  bin=$(mktemp "${TMPDIR:-/tmp}/d0739-zn.XXXXXX") || return 1
  log=$(mktemp "${TMPDIR:-/tmp}/d0739-log.XXXXXX") || { rm -f "$bin"; return 1; }
  if ! (cd "$PWD/go" && GOTELEMETRY=off go build -o "$bin" ./cmd/zn) >"$log" 2>&1; then
    tail -n 60 "$log"
    rm -f "$bin" "$log"
    return 1
  fi
  if ! (cd "$PWD/go" && GOTELEMETRY=off D0739_TOP="$ZN_ROOT" D0739_ZN_BIN="$bin" go test -count=1 -v -timeout 120s -run "^${name}$" "$A/parallel_isolation_test.go") >"$log" 2>&1; then
    tail -n 80 "$log"
    rm -f "$bin" "$log"
    return 1
  fi
  if ! grep -q -- "--- PASS: ${name}" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$bin" "$log"
    return 1
  fi
  rm -f "$bin" "$log"
}

ac4() {
  (
    source "$FENCE" && cd "$PWD/go" && export GOTELEMETRY=off &&
      test -z "$(gofmt -l ./internal/dispatch ./internal/modelstep ./internal/cmd/dispatch ./internal/cmd/wrap ./internal/cmd/hook)" &&
      go vet ./internal/dispatch ./internal/modelstep ./internal/cmd/dispatch ./internal/cmd/wrap ./internal/cmd/hook &&
      go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 ./internal/dispatch ./internal/modelstep ./internal/cmd/dispatch ./internal/cmd/wrap ./internal/cmd/hook ./internal/modtest
  )
}

check "AC1: concurrent offending step does not falsely trip innocent jailed dispatch while external dirtiness is reported distinctly" run_ac_test TestD0739AC1_ParallelOffenderDoesNotTripInnocent
check "AC2: self-reverting offending step recording a forbidden-write violation still trips its own tripwire with clean status" run_ac_test TestD0739AC2_SelfRevertingOffenderTripsOwnWire
check "AC3: macOS write jail allows own worktree commit and .cache while denying main checkout, sibling worktree, and protected .git files" run_ac_test TestD0739AC3_WriteJailAllowsStageAndOwnWorktree
check "AC4: touched Go packages pass gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest" ac4

finish
