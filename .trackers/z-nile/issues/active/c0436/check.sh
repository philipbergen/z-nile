#!/usr/bin/env bash
# Acceptance checks for c0436. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0436 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0436"
FENCE="$PWD/lib/fence.sh"

_C0436_BUILD_DIR=""
_C0436_BUILD_RC=0
_C0436_BUILD_LOG=""
trap '[[ -z $_C0436_BUILD_DIR ]] || rm -rf "$_C0436_BUILD_DIR"' EXIT

# Build ./cmd/zn once in the parent shell. Skipped when AC_LIST=1.
if [[ -z ${AC_LIST:-} ]]; then
  _C0436_BUILD_DIR=$(mktemp -d "${TMPDIR:-/tmp}/c0436-zn.XXXXXX") || {
    _C0436_BUILD_RC=1
  }
  if ((_C0436_BUILD_RC == 0)); then
    export C0436_ZN_BIN="$_C0436_BUILD_DIR/zn"
    _C0436_BUILD_LOG="$_C0436_BUILD_DIR/build.log"
    (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off pickman_signal_jail -- go build -o "$C0436_ZN_BIN" ./cmd/zn) >"$_C0436_BUILD_LOG" 2>&1
    _C0436_BUILD_RC=$?
  fi
fi

gotest() {
  local ac=$1 want=$2 log rc unformatted
  if ((_C0436_BUILD_RC != 0)); then
    [[ -n $_C0436_BUILD_LOG && -f $_C0436_BUILD_LOG ]] && tail -n 80 "$_C0436_BUILD_LOG"
    echo "go build ./cmd/zn failed (rc=$_C0436_BUILD_RC)"
    return 1
  fi
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0436-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0436_TOP="$ZN_ROOT" C0436_ZN_BIN="$C0436_ZN_BIN" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/stage_names_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac4() {
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l ./internal/dispatch ./internal/cmd/dispatch ./internal/cmd/board ./internal/cmd/skills ./internal/cmd/lessons) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/dispatch ./internal/cmd/dispatch ./internal/cmd/board ./internal/cmd/skills ./internal/cmd/lessons)
}

check "AC1: User-facing dispatch messages name z-idea and z-code while stored step keys z-ticket and z-run stay intact" gotest 1 '^TestC0436AC1_'
check "AC2: Board renames Done group label to Landed, keeps Ready column label, and shows closed/retired items as closed outside the Kanban columns" gotest 2 '^TestC0436AC2_'
check "AC3: README.html matches Q1 Option C and zz-rules states the canonical seven-stage plus closed mapping table" gotest 3 '^TestC0436AC3_'
check "AC4: Go hygiene (gofmt, go vet, and affected package tests) passes" ac4

finish
