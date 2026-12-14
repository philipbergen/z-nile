#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"

A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0166"

check "AC1: --for, --diff, --paths, and --mode select relevant lessons via paths: and lesson-areas.md" lune run tests/run -- "$A/relevant-selector.spec.luau"
check "AC2: lessons --check validates paths:, area table, unlisted tags, reachability, and concrete check questions" lune run tests/run -- "$A/check-actionable.spec.luau"
check "AC3: --stale enforces check rewrite on recurrence, --rounds checks configured max with grouped prompt notes, and metrics reports both" lune run tests/run -- "$A/recurrence-and-rounds.spec.luau"
check "AC4: skills and check.sh wire filtered selector, --stale, and --rounds while keeping c0111/c0458 pins green" lune run tests/run -- "$A/skills-and-pins.spec.luau"

finish
