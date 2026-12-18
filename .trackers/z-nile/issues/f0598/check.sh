#!/usr/bin/env bash
# Acceptance checks for f0598. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0598 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0598"

check "AC1: Go hygiene, pure wait_pure.go split, exhaustive hooks, unit suites, and Go watch coverage" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/wait_hygiene_test.go"
check "AC2: Native Go ./zn approve --wait CLI bounds, sub-second local watch, remote fetch fallback, and main-only sync" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/wait_behavior_test.go"
check "AC3: AGENTS.md, zz-rules, and cmd/zn docs, native Go guard-bash hook compatibility, and zero .luau files in acceptance/" \
  bash -c '
    ! find "$1" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    (cd go && go test -v -count=1 "$1/wait_docs_hook_test.go")
  ' _ "$A"

finish
