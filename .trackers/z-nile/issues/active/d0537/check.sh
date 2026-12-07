#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0537"

check "AC1: prMerged fallback vets lagging/errored commits/pulls, skips fallback on match, and fails closed" \
  lune run tests/run -- "$A/pr-merged-fallback.spec.luau"
check "AC2: unit spec and c0117 dispatch.spec.luau regression spec pass" \
  lune run tests/run -- tests/tooling/pr-merged-fallback.spec.luau tests/acceptance/c0117/dispatch.spec.luau

finish
