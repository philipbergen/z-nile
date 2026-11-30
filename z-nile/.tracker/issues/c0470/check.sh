#!/usr/bin/env bash
# Acceptance checks for c0470. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0470 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0470"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
# Seven of the nine specs are in z-nile/tests/slow.tsv (skipped by --affected and --full), so AC1 names all nine.
check "AC1: all nine promoted specs pass on the real engine" \
  lune run tests/run -- \
    tests/acceptance/c0053/commands-claim.spec.luau \
    tests/acceptance/c0053/commands-prep.spec.luau \
    tests/acceptance/c0053/commands-start.spec.luau \
    tests/acceptance/c0116/claims.spec.luau \
    tests/acceptance/c0116/compact-record.spec.luau \
    tests/acceptance/c0116/issue-design.spec.luau \
    tests/acceptance/c0116/recombine.spec.luau \
    tests/acceptance/c0278/readers.spec.luau \
    tests/acceptance/f0399/land.spec.luau
check "AC2: all nine promoted specs pass against the .cache/ stand-in enforcing Overrides: none, (a), and no Test plan or E<n> entries" \
  bash "$HERE/standin/run.sh" "$ZN_ROOT"
echo "AC3 base: $(git -C "$ZN_ROOT" ls-remote --get-url origin) refs/heads/main"
check "AC3: all eight narrowed specs match their merge base with only the reviewed c0470 hunks byte for byte, and c0278/readers stays untouched" \
  python3 "$A/narrow.py" "$ZN_ROOT"

finish
