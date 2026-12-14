#!/usr/bin/env bash
# Acceptance checks for c0556. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0556 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0556"

check "AC1: Go internal/dispatch classifies all steps, aliases, refusals, review modes, and generates exact headless prompts" lune run tests/run -- "$A/steps-and-prompts.spec.luau"
check "AC2: Go internal/dispatch matches dispatch.luau for ParseGrouped, CoveringReview, PlanFiling, RowWritable, PendingFate, ModelID, Describe, and TrailReport" lune run tests/run -- "$A/filing-and-reports.spec.luau"
check "AC3: Go internal/dispatch matches dispatch.luau for Next, gate rules, IsLesson, and PRMergedFrom" lune run tests/run -- "$A/chain-and-gates.spec.luau"
check "AC4: Go internal/dispatch passes gofmt, go vet, stdlib-only/no-CGO/doc-comment checks, unit tests, and non-goal fences" lune run tests/run -- "$A/hygiene-and-non-goals.spec.luau"

finish
