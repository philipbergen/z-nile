#!/usr/bin/env bash
# Acceptance checks for c0582. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# c0582 has no acceptance folder and adds no spec: every criterion is a one-time check.sh line, never promoted.
# Digests are SHA-256 of the file with item ids masked (a compaction renumbers them), computed on prep's prototype.

# AC1: the page-freeze spec is gone, and the node test it ran stays
ac1() {
  local d=tests/acceptance/f0483 # the folder stays; the deleted file is named through it, so no literal path goes missing
  [[ ! -e $d/setup-ui.spec.luau ]] || { echo "the page-freeze spec is still there"; return 1; }
  [[ -f $d/setup-ui.node.js ]] || { echo "the setup-ui node test is gone"; return 1; }
}
check "AC1: the promoted f0483 setup-ui spec is deleted and its setup-ui node test is still there" ac1

# AC2: f0483's finished check.sh runs the node test directly at AC6 (made in c0582's prep commit), nothing else changed
ac2() {
  local f got
  f="$("$ZN_ROOT/zn" find f0483)/check.sh"
  [[ -f $f ]] || { echo "no finished check.sh for f0483 at $f"; return 1; }
  grep -qF -e '" node "$A/setup-ui.node.js" "$PWD/app"' "$f" || { echo "f0483 AC6 does not run setup-ui.node.js on the app"; return 1; }
  if grep -qF -e 'setup-ui.spec' "$f"; then echo "f0483 check.sh still names the deleted spec"; return 1; fi
  got=$(sed -E 's|[fdcR][0-9]{4}|ID|g' "$f" | shasum -a 256 | cut -d' ' -f1)
  [[ $got == 75885c095e58c25ade31fc63b00cd66ddbb164c385181fb3e0dffc8664453548 ]] || { echo "f0483 check.sh differs from the reviewed text: $got"; return 1; }
}
check "AC2: f0483's finished check.sh runs setup-ui.node.js directly at AC6 and is otherwise unchanged" ac2

check "AC3: the setup-ui node test passes against the app" node tests/acceptance/f0483/setup-ui.node.js "$PWD/app"

# AC4: the rewrite list loses only the app-copy mockup line
ac4() {
  local r got
  r=tests/acceptance/c0462/rewrite-list.txt
  [[ -f $r ]] || { echo "the rewrite list is not here"; return 1; }
  if grep -qF -e 'tests/tooling/app-copy.spec.luau ::' "$r"; then echo "the rewrite list still names the app-copy mockup case"; return 1; fi
  got=$(sed -E 's|[fdcR][0-9]{4}|ID|g' "$r" | shasum -a 256 | cut -d' ' -f1)
  [[ $got == 94a3afe9f9e8377be83c11505dc7adbece1c6aa115f8c5fdedfc1959c94082fe ]] || { echo "the rewrite list differs from the reviewed text: $got"; return 1; }
}
check "AC4: c0462's rewrite list no longer names the app-copy mockup case and is otherwise unchanged" ac4

check "AC5: the app-copy spec still passes" lune run tests/run -- tests/tooling/app-copy.spec.luau

finish
