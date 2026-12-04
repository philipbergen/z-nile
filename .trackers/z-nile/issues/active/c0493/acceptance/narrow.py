# c0493 AC5: the three overridden promoted acceptance specs equal their merge base with origin's published main
# (`git ls-remote origin refs/heads/main`, `git merge-base HEAD <tip>`) with exactly the reviewed c0493 hunks
# applied, byte for byte, so any dropped assertion, comment-join, or `do return end` short-circuit is red
# (lesson zz-test/narrowing-pins-the-whole-file).
#
# Two windows (lesson z-design/exact-checks-compare-against-the-merge-base):
#   - stale base (before landing): each file in the merge base holds all old hunks and none of the new; the
#     working-tree file must equal the merge base with exactly the hunks applied.
#   - landed base (after landing on main): each file in the merge base already holds all new hunks and none
#     of the old; the working-tree file must equal that merge base unchanged.
# Any other base (partial hunks, wrong anchor count) fails closed: stop for a re-prep.
#
# Usage: python3 -I narrow.py <checkout> [<target-path> <override-file>]
# (the optional 3-arg form is for prep's mutation check only; check.sh passes only <checkout>).
import pathlib
import subprocess
import sys

R = pathlib.Path(sys.argv[1])
OVERRIDE_TARGET = sys.argv[2] if len(sys.argv) > 3 else None
OVERRIDE_FILE = pathlib.Path(sys.argv[3]) if len(sys.argv) > 3 else None


def git(*args: str) -> bytes:
    return subprocess.run(["git", "-C", str(R), *args], capture_output=True, check=True).stdout


def fail(msg: str) -> None:
    print(msg)
    sys.exit(1)


try:
    tip = git("ls-remote", "origin", "refs/heads/main").decode().split()[0]
except (subprocess.CalledProcessError, IndexError):
    fail("cannot read origin's main with git ls-remote (this check needs the network)")
if subprocess.run(["git", "-C", str(R), "cat-file", "-e", tip + "^{commit}"], capture_output=True).returncode != 0:
    fail(f"origin's main {tip[:8]} is not fetched: fetch origin main first")
MB = git("merge-base", "HEAD", tip).decode().strip()

T = b"\t"

SPECS = [
    (
        "z-nile/tests/acceptance/c0049/spec-isolation.spec.luau",
        [
            (
                "(1a) require @tests/lib/cachepaths",
                b'local fs = require("@lune/fs")\n',
                b'local cachepaths = require("@tests/lib/cachepaths")\nlocal fs = require("@lune/fs")\n',
                False,
            ),
            (
                "(1b) derive SHARED_BY_DESIGN from cachepaths.SHARED_BY_DESIGN",
                b"local SHARED_BY_DESIGN: { [string]: boolean } =\n"
                + T
                + b'{ sim = true, ["tests-run"] = true, dispatch = true, ["watch-net"] = true, bin = true, zn = true }\n',
                b"-- c0493 override: derived from @tests/lib/cachepaths (ALLOWED runtime folders plus EXTERNAL_DIRS)\n"
                + b"local SHARED_BY_DESIGN: { [string]: boolean } = cachepaths.SHARED_BY_DESIGN\n",
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/d0297/select.spec.luau",
        [
            (
                "(2a) non-sequestered spec controls include sel.SPEC_ISOLATION",
                T * 2
                + b"t.expect(sel.affected(c, mixed)).toEqual({ added })\n"
                + T * 2
                + b't.expect(sel.affected(c, mixed, "pickman")).toEqual({ "tests/unit/new.spec.luau" })\n'
                + T * 2
                + b"t.expect(sel.affected(c, { PROMOTED })).toEqual({ PROMOTED })\n"
                + T * 2
                + b't.expect(sel.affected(c, { "z-nile/tests/" .. "acceptance/c0120/docs.spec.luau" })).toEqual({\n'
                + T * 3
                + b'"z-nile/tests/" .. "acceptance/c0120/docs.spec.luau",\n'
                + T * 2
                + b"})\n",
                T * 2
                + b"t.expect(sel.affected(c, mixed)).toEqual({ added, sel.SPEC_ISOLATION })\n"
                + T * 2
                + b't.expect(sel.affected(c, mixed, "pickman")).toEqual({ "tests/unit/new.spec.luau" })\n'
                + T * 2
                + b"t.expect(sel.affected(c, { PROMOTED })).toEqual({ PROMOTED, sel.SPEC_ISOLATION })\n"
                + T * 2
                + b'local zSpec = "z-nile/tests/" .. "acceptance/c0120/docs.spec.luau"\n'
                + T * 2
                + b"local wantZ = { sel.SPEC_ISOLATION, zSpec }\n"
                + T * 2
                + b"table.sort(wantZ)\n"
                + T * 2
                + b"t.expect(sel.affected(c, { zSpec })).toEqual(wantZ)\n",
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0239/stop.spec.luau",
        [
            (
                "(3a) pickman spec edit scopes to ALL (selects z-nile spec-isolation)",
                T * 2 + b'expectScope({ "pickman/src/A.luau", "pickman/tests/unit/a.spec.luau" }, "pickman")\n',
                T * 2 + b'expectScope({ "pickman/src/A.luau", "pickman/tests/unit/a.spec.luau" }, "ALL")\n',
                True,
            ),
        ],
    ),
]

for rel, hunks in SPECS:
    try:
        base = git("show", f"{MB}:{rel}")
    except subprocess.CalledProcessError:
        fail(f"{rel} is not in the merge base {MB[:8]}")
    target_path = OVERRIDE_FILE if (OVERRIDE_TARGET == rel and OVERRIDE_FILE is not None) else R / rel
    try:
        now = target_path.read_bytes()
    except OSError:
        fail(f"{rel} is missing from the checkout")

    old_counts = [base.count(o) for _, o, _, _ in hunks]
    new_counts = [base.count(n) for _, _, n, _ in hunks]
    stale_ok = all(c == 1 for c in old_counts) and all(c == 0 for c in new_counts)
    landed_ok = all(c == 1 for c in new_counts) and all(
        (old_counts[i] == 0) for i, (_, _, _, gone) in enumerate(hunks) if gone
    )
    if stale_ok:
        expected, window = base, "stale base"
        for _, o, n, _ in hunks:
            expected = expected.replace(o, n, 1)
    elif landed_ok:
        expected, window = base, "landed base"
    else:
        detail = "; ".join(
            f"{label}: {oc} old and {nc} new occurrences"
            for (label, _, _, _), oc, nc in zip(hunks, old_counts, new_counts)
        )
        fail(
            f"{rel}: the base {MB[:8]} is neither the stale form c0493 was reviewed against nor the landed form ({detail}): "
            "stop for a re-prep"
        )

    if now != expected:
        a, b = expected.split(b"\n"), now.split(b"\n")
        idx = next((k for k in range(min(len(a), len(b))) if a[k] != b[k]), min(len(a), len(b)))
        want = a[idx].decode(errors="replace") if idx < len(a) else "<end of file>"
        got = b[idx].decode(errors="replace") if idx < len(b) else "<end of file>"
        fail(
            f"{rel}: differs from its merge base {MB[:8]} with exactly the reviewed c0493 hunks, first at line {idx + 1}:\n"
            f"  expected: {want}\n  found:    {got}\n(apply experiments/prototype.patch exactly; if the base moved, stop for a re-prep)"
        )
    print(f"{rel}: {window} {MB[:8]} OK")
