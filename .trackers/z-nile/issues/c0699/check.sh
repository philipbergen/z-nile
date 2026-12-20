#!/usr/bin/env bash
# Acceptance checks for c0699. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0699"

check "AC1: all 116 past done rafts and 6 loose done issues carry a single valid non-empty tributary" \
	lune run tests/run -- "$A/past-tributaries.spec.luau"

check "AC2: earlier-work fallback bucket is empty" \
	bash -c 'out=$("$1/zn" list earlier-work); rc=$?; [ "$rc" -eq 0 ] && [ -z "$out" ] || { echo "earlier-work still contains:"; echo "$out"; exit 1; }' _ "$ZN_ROOT"

check "AC3: zn audit exits 0 with 0 errors" \
	bash -c 'out=$("$1/zn" audit 2>&1); rc=$?; echo "$out"; [ "$rc" -eq 0 ] && grep -q "audit: 0 errors" <<< "$out"' _ "$ZN_ROOT"

check "AC4: tributaries.toml files keep only the listed tributary names" \
	python3 -c '
import os, re, sys
root = sys.argv[1]
allowed = {
    "arcade": {"arcade-work"},
    "artillery": {"artillery-work"},
    "asteroids": {"asteroids-work"},
    "invaders": {"invaders-work"},
    "pickman": {"pickman-work"},
    "portal": {"portal-work"},
    "snake": {"snake-work"},
    "z-nile": {"omarchy", "pipeline", "gate", "stewardship", "velocity", "isenberg", "ui"},
}
bad = []
for proj, want in sorted(allowed.items()):
    p = os.path.join(root, ".trackers", proj, "tributaries.toml")
    with open(p, encoding="utf-8") as f:
        names = set(re.findall(r"^\s*name\s*=\s*[\x22\x27]([^\x22\x27]+)[\x22\x27]", f.read(), re.M))
    if names != want:
        bad.append(f"{proj}: got {sorted(names)}, want {sorted(want)}")
if bad:
    print("\n".join(bad))
    sys.exit(1)
' "$ZN_ROOT"

finish
