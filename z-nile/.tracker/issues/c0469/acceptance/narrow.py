# c0469 AC1: z-nile/tests/acceptance/c0458/walk.spec.luau equals its merge base (git merge-base HEAD <origin's main,
# read with git ls-remote>) with exactly the reviewed c0469 narrowing hunks in cases AC7 and AC9 applied, byte for byte
# (read as bytes), so a deleted or added line anywhere (a `--[[`, a `do return end`, a rebinding, a dropped assertion,
# a reworded comment, a line joined onto a comment, or a changed line ending) is red
# (lesson zz-test/narrowing-pins-the-whole-file).
# Each hunk is applied by anchored substitution, the base's counts of `"rafting"` (2), `"fix"` (1) and each anchor (1)
# are asserted first, and a base that already holds a `c0469 override:` marker is refused: this check runs at
# `./zn finish` and `./zn done`, before the change lands (the base is origin's published main read with git ls-remote,
# so a moved local ref cannot turn the check green; zz-review/sequestration-reference-not-a-ref). The path is spelled
# whole, so a compaction rewrites it.
# Usage: python3 -I narrow.py <checkout> [--override <repo-rel-path>=<file-path>]
# (--override is for prep's mutation check only: check.sh never passes it).
import pathlib
import subprocess
import sys

R = pathlib.Path(sys.argv[1])
OVERRIDES = {}
i = 2
while i < len(sys.argv):
    if sys.argv[i] == "--override" and i + 1 < len(sys.argv):
        rel, path = sys.argv[i + 1].split("=", 1)
        OVERRIDES[rel] = pathlib.Path(path)
        i += 2
    else:
        print(f"unknown argument: {sys.argv[i]}")
        sys.exit(2)


def git(*a):
    return subprocess.run(["git", "-C", str(R), *a], capture_output=True, check=True).stdout


def fail(msg):
    print(msg)
    sys.exit(1)


try:
    tip = git("ls-remote", "origin", "refs/heads/main").decode().split()[0]
except (subprocess.CalledProcessError, IndexError):
    fail("cannot read origin's main with git ls-remote (this check needs the network at finish)")
if subprocess.run(["git", "-C", str(R), "cat-file", "-e", tip + "^{commit}"], capture_output=True).returncode != 0:
    fail(f"origin's main {tip[:8]} is not fetched: fetch origin main first")
MB = git("merge-base", "HEAD", tip).decode().strip()

REL = "z-nile/tests/acceptance/c0458/walk.spec.luau"
HUNKS = [
    (
        "AC7 sized rafting assertion",
        b'\t\t\tt.expect(sized.action).toBe("rafting")\n',
        b'\t\t\t-- c0469 override: accept replacement action "ready" alongside "rafting" once f0464 retires default rafting\n'
        b'\t\t\tt.expect(sized.action == "rafting" or sized.action == "ready").toBe(true)\n',
    ),
    (
        "AC7 unsized fix assertion",
        b'\t\t\tt.expect(work.decide({ rafts = {}, issues = { unsized }, session = "s" }).action).toBe("fix")\n',
        b'\t\t\t-- c0469 override: accept replacement action "ready" alongside unsized "fix" once f0464 retires default rafting\n'
        b'\t\t\tlocal unsizedDecision = work.decide({ rafts = {}, issues = { unsized }, session = "s" })\n'
        b'\t\t\tt.expect(unsizedDecision.action == "fix" or unsizedDecision.action == "ready").toBe(true)\n',
    ),
    (
        "AC9 again rafting assertion",
        b'\t\t\tt.expect(again.action).toBe("rafting")\n',
        b'\t\t\t-- c0469 override: accept replacement action "ready" alongside "rafting" once f0464 retires default rafting\n'
        b'\t\t\tt.expect(again.action == "rafting" or again.action == "ready").toBe(true)\n',
    ),
]

base = git("show", f"{MB}:{REL}")
stale = []
if b"c0469 override:" in base:
    stale.append("the base already holds a c0469 override marker")
rafting_n = base.count(b'"rafting"')
if rafting_n != 2:
    stale.append(f'"rafting" occurs {rafting_n} times, expected 2')
fix_n = base.count(b'"fix"')
if fix_n != 1:
    stale.append(f'"fix" occurs {fix_n} times, expected 1')
for label, old, _new in HUNKS:
    n = base.count(old)
    if n != 1:
        stale.append(f"{label} occurs {n} times, expected 1")
if stale:
    fail(
        f"{REL}: the base {MB[:8]} is not the stale form c0469 was reviewed against "
        f"({'; '.join(stale)}): this check runs at finish, before the change lands; stop for a re-prep"
    )

expected = base
for _label, old, new in HUNKS:
    expected = expected.replace(old, new, 1)

now = (OVERRIDES[REL] if REL in OVERRIDES else R / REL).read_bytes()
if now != expected:
    a, b = expected.split(b"\n"), now.split(b"\n")
    k = next((idx for idx in range(min(len(a), len(b))) if a[idx] != b[idx]), min(len(a), len(b)))
    want = a[k].decode(errors="replace") if k < len(a) else "<end of file>"
    got = b[k].decode(errors="replace") if k < len(b) else "<end of file>"
    fail(
        f"{REL}: differs from its merge base {MB[:8]} with exactly the reviewed c0469 hunks, first at line {k + 1}:\n"
        f"  expected: {want}\n  found:    {got}\n"
        "(apply experiments/prototype.patch exactly; if the base moved, stop for a re-prep)"
    )

print(f"{REL} matches merge base {MB[:8]} with exactly the reviewed c0469 hunks")
