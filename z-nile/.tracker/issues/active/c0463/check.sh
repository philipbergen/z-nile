#!/usr/bin/env bash
# Acceptance checks for c0463. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0463 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0463"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: z-nile/engine/checkpaths.luau is the single check.sh reader and existing c0120/c0371/tooling checkpaths specs pass" \
  lune run tests/run -- "$A/single-reader.spec.luau" \
    tests/acceptance/c0120/check-paths.spec.luau \
    tests/acceptance/c0371/uses-module.spec.luau \
    tests/acceptance/c0371/touched-from-home.spec.luau \
    tests/acceptance/c0371/check-paths-homes.spec.luau \
    tests/tooling/checkpaths-review.spec.luau
check "AC2: static path lint rejects non-home-relative paths and home-frame zn find/members prefixed with ZN_ROOT" \
  lune run tests/run -- "$A/paths.spec.luau"
check "AC3: static sequestration lint rejects unpinned branch-editable reads per file and accepts sequestered, write, exclude, hash-pinned, and merge-base-pinned forms" \
  lune run tests/run -- "$A/sequestration.spec.luau"
check "AC4: ./zn check statically rejects bad paths and unpinned branch-editable reads before running check.sh and still runs clean and historical done checks" \
  lune run tests/run -- "$A/check-cli.spec.luau"
check "AC5: ./zn promote-check statically rejects bad paths and unpinned branch-editable reads before copying specs and passes clean items" \
  lune run tests/run -- "$A/promote-cli.spec.luau" tests/acceptance/c0116/promote.spec.luau
check "AC6: z-nile/engine/checkpaths.luau satisfies scanning-loop rules and zz-test and z-design restate the static lint" \
  lune run tests/run -- "$A/docs-and-loops.spec.luau" tests/acceptance/c0193/tree.spec.luau
check "AC7: enforced lessons are graduated into graduated.tsv, their files removed, legacy-lessons updated, and lessons --check passes" \
  bash -c 'lune run tests/run -- "$1/graduation.spec.luau" && "$ZN_ROOT/zn" lessons --check' _ "$A"

finish
