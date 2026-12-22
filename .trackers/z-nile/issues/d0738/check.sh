#!/usr/bin/env bash
# Acceptance checks for d0738. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0738 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0738"
FENCE="$PWD/lib/fence.sh"

_D0738_BUILD_DIR=""
_D0738_BUILD_RC=0
_D0738_BUILD_LOG=""
trap '[[ -z $_D0738_BUILD_DIR ]] || rm -rf "$_D0738_BUILD_DIR"' EXIT

# Build ./cmd/zn once in the parent shell (ac.sh runs each `check` callback in a command-substitution subshell,
# where traps are reset and variable assignments do not propagate back). Skipped when AC_LIST=1.
if [[ -z ${AC_LIST:-} ]]; then
  _D0738_BUILD_DIR=$(mktemp -d "${TMPDIR:-/tmp}/d0738-zn.XXXXXX") || {
    _D0738_BUILD_RC=1
  }
  if ((_D0738_BUILD_RC == 0)); then
    export D0738_ZN_BIN="$_D0738_BUILD_DIR/zn"
    _D0738_BUILD_LOG="$_D0738_BUILD_DIR/build.log"
    (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off pickman_signal_jail -- go build -o "$D0738_ZN_BIN" ./cmd/zn) >"$_D0738_BUILD_LOG" 2>&1
    _D0738_BUILD_RC=$?
  fi
fi

gotest() {
  local ac=$1 want=$2 log rc unformatted
  if ((_D0738_BUILD_RC != 0)); then
    [[ -n $_D0738_BUILD_LOG && -f $_D0738_BUILD_LOG ]] && tail -n 80 "$_D0738_BUILD_LOG"
    echo "go build ./cmd/zn failed (rc=$_D0738_BUILD_RC)"
    return 1
  fi
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/d0738-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off D0738_TOP="$ZN_ROOT" D0738_ZN_BIN="$D0738_ZN_BIN" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/main_fence_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac5() {
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/boundcmd ./internal/cmd/guardutil ./internal/cmd/guardbash ./internal/cmd/hook ./internal/cmd/wrap ./internal/dispatch ./internal/cmd/dispatch ./internal/gitx ./internal/znguards ./internal/modtest)
}

check "AC1: z-run copies prompt.md under .cache/dispatch/<id>/prompt.md and never passes a main-checkout .trackers prompt path" gotest 1 '^TestD0738AC1_'
check "AC2: zn hook pre-edit refuses main-checkout edits outside .cache/ from worktree or dispatched sessions while allowing worktree, .cache/, stage, and human main sessions" gotest 2 '^TestD0738AC2_'
check "AC3: zn hook pre-bash refuses git mutations targeting main and shell redirects outside .cache/ while allowing read-only git and worktree/.cache writes" gotest 3 '^TestD0738AC3_'
check "AC4: z-nile/bin/git refuses git mutations targeting main leaving main untouched while allowing read-only status and worktree mutations" gotest 4 '^TestD0738AC4_'
check "AC5: Go hygiene (gofmt, go vet, sigguard, znguards, gitx, affected package tests including modtest) passes" ac5

finish
