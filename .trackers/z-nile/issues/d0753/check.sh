#!/usr/bin/env bash
# Acceptance checks for d0753. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0753 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0753"
FENCE="$PWD/lib/fence.sh"

run_ac_test() {
  local jailed="$1"
  local name="$2"
  local bin log
  bin=$(mktemp "${TMPDIR:-/tmp}/d0753-znlive.XXXXXX") || return 1
  log=$(mktemp "${TMPDIR:-/tmp}/d0753-log.XXXXXX") || { rm -f "$bin"; return 1; }
  if ! (cd "$PWD/go" && GOTELEMETRY=off go build -o "$bin" ./cmd/znlive) >"$log" 2>&1; then
    tail -n 60 "$log"
    rm -f "$bin" "$log"
    return 1
  fi
  if [[ "$jailed" == "jailed" ]]; then
    if ! (source "$FENCE" && cd "$PWD/go" && export GOTELEMETRY=off D0753_ZNLIVE_BIN="$bin" &&
      pickman_signal_jail -- go test -count=1 -v -timeout 60s -run "^${name}$" "$A/no_jailed_autostart_test.go") >"$log" 2>&1; then
      tail -n 80 "$log"
      rm -f "$bin" "$log"
      return 1
    fi
  else
    if ! (cd "$PWD/go" && export GOTELEMETRY=off D0753_ZNLIVE_BIN="$bin" &&
      go test -count=1 -v -timeout 60s -run "^${name}$" "$A/no_jailed_autostart_test.go") >"$log" 2>&1; then
      tail -n 80 "$log"
      rm -f "$bin" "$log"
      return 1
    fi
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
      test -z "$(gofmt -l ./internal/livecmd)" &&
      go vet ./internal/livecmd &&
      go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 ./internal/livecmd ./internal/modtest
  )
}

check "AC1: sandboxed client refuses cold default-dir autostart without creating state directory or spawning daemon" run_ac_test jailed TestD0753AC1_SandboxedClientRefusesDefaultAutostart
check "AC2: named fixture state directory still autostarts under sandbox and answers write op" run_ac_test jailed TestD0753AC2_NamedFixtureDirAutostarts
check "AC3: warm default-dir dial succeeds under sandbox and unsandboxed host still autostarts cold default dir" run_ac_test unjailed TestD0753AC3_WarmDefaultAndUnsandboxedAutostart
check "AC4: internal/livecmd and internal/modtest pass gofmt, go vet, cmd/sigguard, and go test -count=1" ac4

finish