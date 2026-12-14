#!/usr/bin/env bash
# Acceptance checks for c0496. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0496 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0496"

check "AC1: Root .models.toml configures [clis.agy.review] to Claude Sonnet 5.5 and Opus 5.5 while preserving writers and resolving every tier" \
  lune run tests/run -- "$A/agy-opus-sonnet.spec.luau"
check "AC2: .models.toml comments, zz-rules/SKILL.md, and fakecli default agy catalog reflect the Claude review lineup" \
  lune run tests/run -- "$A/agy-opus-sonnet.spec.luau"

finish
