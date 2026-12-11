# E12 (round 3, design-review-003 F9): SETUP.md says node is required for z-nile's gate, which runs the app page's node checks
# in a stage of its own. Usage: python3 -I setup-edit.py <SETUP.md>  (E12 applies it to the worktree's copy and reverts it).
import sys

p = sys.argv[1]
s = open(p).read()


def rep(old, new):
    global s
    assert s.count(old) == 1, (old[:80], s.count(old))
    s = s.replace(old, new)


rep("preinstalled on GitHub runners. The full gate needs it: the raft board's page script is tested under node (`z-nile/tests/acceptance/c0042/smoke.spec.luau`) |",
    "preinstalled on GitHub runners. z-nile's gate needs it: whenever the gate picks z-nile its `app page (node)` stage runs the app page's checks in node (f0578), and the raft board's page script is tested under node (`z-nile/tests/acceptance/c0042/smoke.spec.luau`) |")
rep("and optionally `go` 1.24+ (for `znlive`) and `node` (for board tests).",
    "`node` (z-nile's gate runs the app page's checks and the board tests in it), and optionally `go` 1.24+ (for `znlive`).")
open(p, "w").write(s)
print("node required in", p)
