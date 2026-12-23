#!/usr/bin/env bash
# Acceptance checks for c0144. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0144 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0144"
FENCE="$PWD/lib/fence.sh"
BIN_DIR=$(mktemp -d "${TMPDIR:-/tmp}/c0144-bin.XXXXXX") || exit 1
trap '[[ -n ${BIN_DIR:-} ]] && rm -rf -- "$BIN_DIR"' EXIT

gotest() {
  local ac=$1 file=$2 want=$3 log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0144 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0144-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0144_TOP="$ZN_ROOT" C0144_BIN_DIR="$BIN_DIR" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/$file") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac5() {
  local unformatted imports
  [[ -d "$PWD/go/internal/termstyle" ]] || { echo "missing go/internal/termstyle"; return 1; }
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  imports=$(cd "$PWD/go" && go list -f '{{join .Imports "\n"}}' ./internal/termstyle) || return 1
  if printf '%s\n' "$imports" | grep -q '^znile/internal/cmd/'; then
    echo "internal/termstyle must not import internal/cmd/*:"
    printf '%s\n' "$imports"
    return 1
  fi
  if grep -rnE '\\x1b\[(35|45|95|105)[;m]' "$PWD/go/internal/termstyle"; then
    echo "internal/termstyle must not contain purple/magenta ANSI SGR codes"
    return 1
  fi
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/termstyle ./internal/modtest ./cmd/zn ./internal/cmd/status ./internal/cmd/query ./internal/cmd/audit ./internal/cmd/busy ./internal/cmd/metrics ./internal/cmd/lessons ./internal/cmd/capture ./internal/cmd/check ./internal/cmd/deliveryutil ./internal/cmd/spend)
}

check "AC1: piped output stays plain with zero ANSI codes, NO_COLOR and --no-color/--color=never suppress escapes, --color=always overrides, and invalid --color exits 2" gotest 1 c0144_acceptance_test.go '^TestC0144AC1_'
check "AC2: styled zn status groups by project and state, aligns columns with distinct non-purple type/state colors, truncates titles to COLUMNS with ellipsis, and styles single-item status" gotest 2 c0144_acceptance_test.go '^TestC0144AC2_'
check "AC3: styled list, members, busy, audit, check, metrics, lessons, workstreams, capture, and spend emit non-purple ANSI styling and preserve exit codes and key anchors" gotest 3 c0144_acceptance_test.go '^TestC0144AC3_'
check "AC4: OSC 8 file:// hyperlinks emit when supported and fall back cleanly with Unicode glyphs to ASCII under ZN_HYPERLINKS=0, TERM=dumb, and LC_ALL=C" gotest 4 c0144_acceptance_test.go '^TestC0144AC4_'
check "AC5: internal/termstyle is acyclic and purple-free, and gofmt, go vet, sigguard, modtest, and affected command package tests pass" ac5

finish
