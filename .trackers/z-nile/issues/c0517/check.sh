#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"

A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0517"

check "AC1: lessons --stats classifies active lessons using committed harvest citations and strictly post-lesson shipped defects" lune run tests/run -- "$A/stats-report.spec.luau"
check "AC2: lessons --stats ignores uncommitted working-tree state, enforces exclusive flags, keeps --graduate intact, and updates docs" lune run tests/run -- "$A/stats-guards.spec.luau"

finish
