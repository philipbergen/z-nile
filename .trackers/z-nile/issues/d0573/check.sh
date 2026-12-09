#!/usr/bin/env bash
# Acceptance checks for d0573. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0573 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0573"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: c0520/frontmatter-store.spec.luau uses concatenated path with zero legacy-pattern matches and preserves unaffected lines under whole-file pin checks" lune run tests/run -- "$A/legacy-literal.spec.luau"
check "AC2: c0044/guard.spec.luau passes with zero legacy filename matches" lune run tests/run -- tests/acceptance/c0044/guard.spec.luau
check "AC3: c0520/frontmatter-store.spec.luau passes with runtime legacy document error check intact" lune run tests/run -- tests/acceptance/c0520/frontmatter-store.spec.luau

finish
