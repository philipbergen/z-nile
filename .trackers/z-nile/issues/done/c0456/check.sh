#!/usr/bin/env bash
# Acceptance checks for c0456. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0456 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0456"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: graduated.tsv holds the folded skill rows with valid destinations and their lesson files are gone" lune run tests/run -- "$A/graduated.spec.luau"
check "AC2: exactly the first 20 eligible lessons at merge base are deleted and recorded in graduated.tsv" bash -c '[[ "$(git hash-object "$1/experiments/fold-lib.luau")" == "d48470cca20674eb98d9216df013fc27767ed723" ]] && [[ "$(git hash-object "$1/experiments/fold-audit.luau")" == "b88488a62e0824ee82b8dd7913872d10e1c1188c" ]] && [[ "$(git hash-object "$1/experiments/fold-audit.spec.luau")" == "cf4e4d239d337299921f06b57a2fc30c126ebddb" ]] && lune run tests/run -- "$1/experiments/fold-audit.spec.luau" && lune run "$1/experiments/fold-audit.luau" -- --lessons "$(git merge-base origin/main HEAD)"' _ "$HERE"
check "AC3: skill edits are add-only bullets in valid sections, z-design/SKILL.md is unchanged, and no other harvest.md changed" bash -c '[[ "$(git hash-object "$1/experiments/fold-lib.luau")" == "d48470cca20674eb98d9216df013fc27767ed723" ]] && [[ "$(git hash-object "$1/experiments/fold-audit.luau")" == "b88488a62e0824ee82b8dd7913872d10e1c1188c" ]] && lune run "$1/experiments/fold-audit.luau" -- --diff "$(git merge-base origin/main HEAD)"' _ "$HERE"
check "AC4: ./zn lessons --check passes" "$ZN_ROOT/zn" lessons --check
check "AC5: the five narrowed promoted specs and existing skill-doc specs pass" lune run tests/run -- tests/acceptance/c0115/layout.spec.luau tests/acceptance/c0119/scope-lessons.spec.luau tests/acceptance/c0156/docs.spec.luau tests/acceptance/c0172/merge.spec.luau tests/acceptance/f0461/docs.spec.luau tests/acceptance/c0111/skill-docs.spec.luau tests/acceptance/c0115/readme.spec.luau tests/acceptance/c0193/docs.spec.luau tests/acceptance/c0266/docs.spec.luau

finish
