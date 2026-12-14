#!/usr/bin/env bash
# Acceptance checks for c0515. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0515 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0515"

check "AC1: zn eval runs catch, clean, and injection fixtures concurrently and prints terminal scorecard and TSV" lune run tests/run -- "$A/eval-cli.spec.luau"
check "AC2: zn eval fails closed on invalid flags, bounds, manifests, escaping paths, and CLI errors" lune run tests/run -- "$A/eval-guards.spec.luau"
check "AC3: go.mod stays stdlib-only, check.sh skips zn eval, starter fixtures exist, and zz-rules documents eval" lune run tests/run -- "$A/eval-non-goals.spec.luau"
check "AC4: gofmt, go vet, and Go unit tests pass for internal/eval and cmd/zn" lune run tests/run -- "$A/eval-go-suite.spec.luau"

finish
