#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"

A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0519"

check "AC1: early-killed dispatch clears stale measure.txt and progress clears prior WAITING text" lune run tests/run -- "$A/quota-fail-fast-measure.spec.luau"
check "AC2: runner QUOTA_WAIT_SECONDS=60 fast-kill, non-progress timer, and all-adapter progress clear" lune run tests/run -- tests/tooling/quota-fail-fast.spec.luau

finish
