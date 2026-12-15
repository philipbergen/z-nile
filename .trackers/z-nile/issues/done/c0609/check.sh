#!/usr/bin/env bash
# Acceptance checks for c0609. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0609 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0609"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: Luau origin/main settings.toml reader parses all five [gate] switches and fails closed" lune run tests/run -- "$A/settings-luau.spec.luau"
check "AC2: Go settings reader, setup, and command handlers honor all five [gate] switches from origin/main only" lune run tests/run -- "$A/settings-go.spec.luau"
check "AC3: narrowed app page (node) stage, shared GOCACHE, and go_test_cache with -count=1 kept in full and watch-net" lune run tests/run -- "$A/gate-app-gocache.spec.luau"
check "AC4: mutants, lessons_harvest, and pre_code_approval ceremony switches enforced from origin/main only" lune run tests/run -- "$A/ceremony-switches.spec.luau"
check "AC5: detached async sync board refresh, --sync-board opt-in, --board-only lock, and reap shelter" lune run tests/run -- "$A/sync-async.spec.luau"
check "AC6: protected files, TOOLING allowlist, fixture isolation, and restated skills and usage docs" lune run tests/run -- "$A/docs-and-guards.spec.luau"

finish
