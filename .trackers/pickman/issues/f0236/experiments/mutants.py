#!/usr/bin/env python3
"""Mutation check for f0236's regular-pill glow rules.

Run from the repo root against a detached prototype worktree containing f0234+f0235+f0236:
    ./zn run --time 600 -- python3 -I .trackers/pickman/issues/f0236/experiments/mutants.py /path/to/proto/pickman

Edits only the listed source files in the target pickman/ directory, restores them after every mutant
and on SIGINT/SIGTERM, and asserts every mutant fails on an assertion (not a load or runtime error).
"""
from __future__ import annotations

import pathlib
import signal
import subprocess
import sys

if len(sys.argv) != 2:
    sys.exit("usage: mutants.py <path-to-prototype-pickman-dir>")

pickman = pathlib.Path(sys.argv[1]).resolve()
if "proto-" not in str(pickman):
    sys.exit(f"refusing non-prototype directory: {pickman}")

here = pathlib.Path(__file__).resolve().parent
specs_dir = here.parent / "acceptance"

VIEW = pickman / "src/shared/Logic/View/init.luau"
PV = pickman / "src/client/PelletView.luau"
GD = pickman / "game-design.md"
ARCH = pickman / "architecture.md"

MUTANTS = [
    ("G1 includes power pellets", VIEW, 'if slot.kind == "pellet" then', 'if slot.kind == "pellet" or slot.kind == "power" then', "glow.spec.luau"),
    ("G2 wrong cell size 6", VIEW, "cellTiles = 7,", "cellTiles = 6,", "glow.spec.luau"),
    ("G3 slab at wall height (z-fight)", VIEW, "bottom = 9.2,", "bottom = 9.0,", "glow.spec.luau"),
    ("G4 slab above ghosts", VIEW, "height = 0.5,", "height = 1.0,", "glow.spec.luau"),
    ("G5 colour too close to beacon", VIEW, "color = table.freeze({ r = 40, g = 230, b = 120 } :: Rgb),", "color = table.freeze({ r = 255, g = 180, b = 170 } :: Rgb),", "glow.spec.luau"),
    ("R1 ignores elevated", VIEW, "if not elevated or total == 0 or inside then", "if total == 0 or inside then", "rule.spec.luau"),
    ("R2 ignores inside clearance", VIEW, "if not elevated or total == 0 or inside then", "if not elevated or total == 0 then", "rule.spec.luau"),
    ("R3 inclusive clearance boundary", VIEW, "pose.x > r.x0 - pad", "pose.x >= r.x0 - pad", "rule.spec.luau"),
    ("R4 ignores dimming (always min)", VIEW, "out[i] = g.maxTransparency - span * (left / total)", "out[i] = g.minTransparency", "rule.spec.luau"),
    ("R5 empty region stays visible", VIEW, "if left == 0 then\n\t\t\t\tout[i] = 1", "if left == 0 then\n\t\t\t\tout[i] = g.maxTransparency", "rule.spec.luau"),
    ("R6 missing presence treated present", VIEW, "if present[idx] == true then", "if present[idx] ~= false then", "rule.spec.luau"),
    ("P1 glow parented under Pellets", PV, "glow.Parent = glowModel", "glow.Parent = model", "pellets.spec.luau"),
    ("P2 built visible", PV, "glow.Transparency = 1", "glow.Transparency = 0.5", "pellets.spec.luau"),
    ("P3 writes every frame", PV, "if h.glowShown[i] ~= tr then", "if true then", "pellets.spec.luau"),
    ("P4 passes nil pose to pillGlows", PV, "View.pillGlows(h.glowRegions, h.present, elevated, at)", "View.pillGlows(h.glowRegions, h.present, elevated, nil)", "pellets.spec.luau"),
    ("D1 game-design missing prep marker", GD, "**(prep)**, the user may veto any: regular pills", "the user may veto any: regular pills", "docs.spec.luau"),
    ("D2 architecture missing f0236", ARCH, "; the regular pills' region glows and dimming (f0236) |", " |", "docs.spec.luau"),
]

originals = {p: p.read_text() for p in {VIEW, PV, GD, ARCH}}


def restore(*_args):
    for p, text in originals.items():
        p.write_text(text)


signal.signal(signal.SIGINT, lambda *a: (restore(), sys.exit(130)))
signal.signal(signal.SIGTERM, lambda *a: (restore(), sys.exit(143)))

try:
    failed = 0
    for name, path, old, new, spec in MUTANTS:
        src = originals[path]
        if src.count(old) != 1:
            print(f"ERROR {name}: pattern count {src.count(old)} != 1 in {path.name}")
            failed += 1
            continue
        path.write_text(src.replace(old, new, 1))
        try:
            proc = subprocess.run(
                ["lune", "run", "tests/run", "--", str(specs_dir / spec)],
                cwd=str(pickman),
                capture_output=True,
                text=True,
                timeout=120,
            )
        finally:
            restore()
        out = proc.stdout + proc.stderr
        if proc.returncode == 0:
            print(f"SURVIVED {name}")
            failed += 1
        elif "expected" in out or "FAIL" in out:
            print(f"KILLED {name}")
        else:
            print(f"ERROR {name}: unexpected failure:\n{out[-400:]}")
            failed += 1
    if failed:
        sys.exit(f"{failed} mutant(s) survived or errored")
    print(f"ALL {len(MUTANTS)} mutants killed")
finally:
    restore()
