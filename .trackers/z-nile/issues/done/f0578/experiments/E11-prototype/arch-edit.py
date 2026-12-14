# Adds f0578's Layout row to a copy of z-nile/skills/zz-arch/SKILL.md. Usage: python3 -I arch-edit.py <SKILL.md>
import sys
p = sys.argv[1]; s = open(p).read()
anchor = "| the shared runner and harness, the tooling's specs, its structural rules and z-nile's promoted specs; they run from z-nile's home, `z-nile/` |\n"
assert s.count(anchor) == 1
row = ("| `z-nile/app/index.html`, `z-nile/app/live.js`, `z-nile/tests/tooling/app-surfaces.node.js` | the app page: its registry of surfaces (`SURFACES`), "
       "its kit, one `<script data-mock>` block for each surface not live yet (each holds its own made-up data) and its shell; the data layer, whose one "
       "table paints each live surface from the daemon's facts; and the gate's node check of both. A UI ticket changes the in-app mock in "
       "`z-nile/app/index.html` first when its design differs from it, and when built it registers its surfaces live in `z-nile/app/live.js` and "
       "deletes their mock blocks in the same change. |\n")
s = s.replace(anchor, anchor + row)
open(p, "w").write(s)
print("Layout row added to", p)
