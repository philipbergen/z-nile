#!/usr/bin/env bash
# Acceptance checks for f0480. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0480 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0480"

check "AC1: znbuild.sh builds one 0755 executable carrying znlive, web assets and bounded.pl with working zn run, zn live and zn app" lune run tests/run -- "$A/payload-cmds.spec.luau"
check "AC2: zn install writes 0755 /usr/local/bin/zn as root and 0755 ~/.local/bin/zn as user with PATH order warning" lune run tests/run -- "$A/install.spec.luau"
check "AC3: every built zn records pickman's z-nile/ commit and zn version prints it" lune run tests/run -- "$A/version.spec.luau"
check "AC4: bare zn sets ZN_TOP/ZN_CWD and runs its own engine while ./zn in a feature worktree runs the worktree engine" lune run tests/run -- "$A/path-dispatch.spec.luau"
check "AC5: shared zn unpacks per-user private 0700 caches under ~/.cache/zn/<id>" lune run tests/run -- "$A/shared-cache.spec.luau"
check "AC6: done and sync rebuild ~/.local/bin/zn from origin/main only when z-nile/ commit changed" lune run tests/run -- "$A/refresh-user.spec.luau"
check "AC7: done and sync never write root/foreign /usr/local/bin/zn and print sudo zn install when older" lune run tests/run -- "$A/refresh-system.spec.luau"
check "AC8: Go formatting, go vet and unit tests pass across z-nile/go packages" lune run tests/run -- "$A/go-suite.spec.luau"

finish
