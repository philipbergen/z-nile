#!/usr/bin/env bash
# Acceptance checks for d0748. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0748 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0748"
FENCE="$PWD/lib/fence.sh"

run_ac_test() {
  local name="$1"
  local bin log
  bin=$(mktemp "${TMPDIR:-/tmp}/d0748-zn.XXXXXX") || return 1
  log=$(mktemp "${TMPDIR:-/tmp}/d0748-log.XXXXXX") || { rm -f "$bin"; return 1; }
  if ! (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go build -o "$bin" ./cmd/zn) >"$log" 2>&1; then
    tail -n 60 "$log"
    rm -f "$bin" "$log"
    return 1
  fi
  if ! (source "$FENCE" && test -z "$(gofmt -l "$A")" && cd "$PWD/go" && GOTELEMETRY=off D0748_ZN_BIN="$bin" pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "^${name}$" "$A/readonly_config_test.go") >"$log" 2>&1; then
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

ac3() {
  (
    source "$FENCE" && cd "$PWD/go" && export GOTELEMETRY=off &&
      test -z "$(gofmt -l ./internal/dispatch ./internal/cmd/wrap)" &&
      go vet ./internal/dispatch ./internal/cmd/wrap &&
      go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 ./internal/dispatch ./internal/cmd/wrap ./internal/modtest
  )
}

check "AC1: read-only git config lookups through zn wrap -- git exit cleanly without recording violations" run_ac_test TestD0748AC1_ReadOnlyGitConfigAllowed
check "AC2: mutating, conflicting, dangling, and unknown-flag git config calls through zn wrap -- git refuse with exit 1 and record wrap-git violations" run_ac_test TestD0748AC2_MutatingAndUnknownGitConfigRefused
check "AC3: touched Go packages pass gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest" ac3

finish
