#!/usr/bin/env bash
# Acceptance checks for f0486. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0486 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0486"

check "AC1: zn release builds zn-darwin-arm64 from origin/main, writes SHA256SUMS and first-install notes, syncs commit and creates release on philipbergen/z-nile while keeping zn release <R-id> on engine" lune run tests/run -- "$A/release.spec.luau"
check "AC2: downloaded zn-darwin-arm64 and SHA256SUMS pass shasum -a 256 -c and install 0755 ~/.local/bin/zn with no checkout" lune run tests/run -- "$A/first-install.spec.luau"
check "AC3: zn upgrade checks GitHub compare API before downloading, upgrades atomically on behind with matching SHA-256, and deletes download leaving zn unchanged on mismatch" lune run tests/run -- "$A/upgrade.spec.luau"
check "AC4: zn upgrade downloads nothing and leaves zn unchanged on identical, ahead, diverged, unknown commit, API error, or unknown flags" lune run tests/run -- "$A/upgrade-guards.spec.luau"
check "AC5: zn upgrade exits non-zero and changes nothing when repository has no release or installed zn is owned by root/another user (printing sudo zn upgrade)" lune run tests/run -- "$A/upgrade-refusals.spec.luau"
check "AC6: Go formatting, go vet, and release/upgrade unit tests pass across z-nile/go/internal/release and z-nile/go/cmd/zn" lune run tests/run -- "$A/go-suite.spec.luau"

finish
