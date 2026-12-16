#!/usr/bin/env bash
# Acceptance checks for c0614. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0614 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0614"

check "AC1: check.sh --static and --affected scope stylua and selene to changed-blob .luau files with config and --full fallback" lune run tests/run -- "$A/luau-incremental.spec.luau"
check "AC2: check.sh --static and --affected cache passing rojo sourcemap, rojo build, and luau-lsp analyze per project home" lune run tests/run -- "$A/home-static-cache.spec.luau"
check "AC3: Luau zn done replaces pre-push serial gh calls with a post-push batched GraphQL and concurrent PR reconciliation pass" lune run tests/run -- "$A/done-pr-batch-luau.spec.luau"
check "AC4: Go internal/cmd/done mirrors post-push batched GraphQL and concurrent PR reconciliation with unit and landing tests" lune run tests/run -- "$A/done-pr-batch-go.spec.luau"
check "AC5: static-cache guards, cachepaths, watch-net override, and skills/docs stay in sync" lune run tests/run -- "$A/guards-and-docs.spec.luau"

finish
