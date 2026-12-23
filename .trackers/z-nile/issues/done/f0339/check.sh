#!/usr/bin/env bash
# Acceptance checks for f0339. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0339 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0339"

check "AC1: Go hygiene, pure internal/explainer, exhaustive hooks, and Go unit suites" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/explainer_hygiene_test.go"
check "AC2: Native Go ./zn explain validation and ./zn approve opener, /dev/tty [y/N], TOCTOU, and warning matrix" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/explain_approve_test.go"
check "AC3: Template, ./zn --help, skills, README, no-approval refusal, zero .luau files in acceptance/, and Go watch coverage" \
  bash -c '
    ! find "$1" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    (cd go && go test -v -count=1 "$1/docs_and_template_test.go")
  ' _ "$A"
check "AC4: f0339 own explainer page passes ./zn explain f0339" \
  bash -c '"$ZN_ROOT/zn" explain f0339'

finish
