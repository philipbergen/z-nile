#!/usr/bin/env bash
# Acceptance checks for c0494. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0494 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0494"

check "AC1: ./zn doctor --models queries live CLI catalogs, fails fast naming stale keys and replacements, never caches or rewrites" lune run tests/run -- "$A/doctor-models.spec.luau"
check "AC2: ./zn dispatch preflights the live CLI catalog and fails fast before starting the step when configured models are missing" lune run tests/run -- "$A/dispatch-preflight.spec.luau"
check "AC3: ./zn idea preflights the live CLI catalog and fails fast before spending a token when configured models are missing" lune run tests/run -- "$A/idea-preflight.spec.luau"
check "AC4: the four real-repo lineup specs assert structural invariants on .models.toml and keep exact pins on synthetic fixtures" lune run tests/run -- "$A/lineup-invariants.spec.luau"
check "AC5: main usage, zz-rules, zz-arch, and SETUP.md document ./zn doctor --models and live CLI preflight" lune run tests/run -- "$A/docs-preflight.spec.luau"

finish
