#!/usr/bin/env bash
# Acceptance checks for c0794. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0794 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0794"

check "AC1: z-nile/tests/acceptance/c0316/c0316_test.go passes TestC0316AC4_GatesAndTrace with c0020 chore fixture" bash -c '
  source "$ZN_ROOT/z-nile/lib/fence.sh"
  tmpdir=$(mktemp -d "${TMPDIR:-/tmp}/c0794-run.XXXXXX") || exit 1
  trap "rm -rf \"$tmpdir\"" EXIT
  bin="$tmpdir/zn"
  (cd "$PWD/go" && GOTELEMETRY=off go build -o "$bin" ./cmd/zn) || exit 1
  cd "$PWD/go" && GOTELEMETRY=off \
    C0316_TOP="$ZN_ROOT" \
    C0316_ITEM_DIR="$ZN_ROOT/.trackers/z-nile/issues/done/c0316" \
    C0316_ZN_BIN="$bin" \
    pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "^TestC0316AC4_GatesAndTrace$" "$ZN_ROOT/z-nile/tests/acceptance/c0316/c0316_test.go"
'

finish
