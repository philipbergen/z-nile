#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"

A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0516"

check "AC1: --for ranks non-core matches by Okapi BM25 over Problem+Design, caps at default 15 / --limit K, and preserves core lessons" lune run tests/run -- "$A/bm25-ranking.spec.luau"
check "AC2: --limit flag validation exits 2 on bad or standalone usage and docs name --limit" lune run tests/run -- "$A/bm25-flags.spec.luau"

finish
