#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"

A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0518"

check "AC1: vetMain accepts watch-passed while rejecting siblings, mixed commits, and agent wrapper pushes" lune run tests/run -- "$A/watch-passed-tripwire.spec.luau"
check "AC2: trackerstate single definition reused by watchcmd" lune run tests/run -- tests/tooling/watch-passed-tripwire.spec.luau

finish
