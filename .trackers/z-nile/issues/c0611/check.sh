#!/usr/bin/env bash
# Acceptance checks for c0611. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0611 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0611"

check "AC1: hooks route to native Go zn hook subcommands with zero lune, perl, or git rev-parse" lune run tests/run -- "$A/hooks-routing.spec.luau"
check "AC2: zn list drops whole-tree audit, spawns zero git locally, and finishes under 15 ms" lune run tests/run -- "$A/fast-list.spec.luau"
check "AC3: host.Locate and LocalGitPlaces resolve local repos and worktrees with zero git spawns" lune run tests/run -- "$A/fast-locate.spec.luau"
check "AC4: Go quality gates, cachepaths, restated docs, and narrowed Overrides specs pass" lune run tests/run -- "$A/go-and-docs.spec.luau"

finish
