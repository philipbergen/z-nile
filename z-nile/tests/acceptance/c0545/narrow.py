# c0545 AC4: the three overridden promoted acceptance specs equal their merge base with origin's published main
# (`git ls-remote origin refs/heads/main`, `git merge-base HEAD <tip>`) with exactly the reviewed c0545 hunks
# applied, byte for byte, so any dropped assertion, comment-join, or `do return end` short-circuit is red
# (zz-test whole-file pin rule).
#
# Two windows:
#   - stale base (before landing): each file in the merge base holds all old hunks and none of the new; the
#     working-tree file must equal the merge base with exactly the hunks applied.
#   - landed base (after landing on main): each file in the merge base already holds all new hunks and none
#     of the old; the working-tree file must equal that merge base unchanged.
# Any other base (partial hunks, wrong anchor count, or missing file) fails closed: stop for a re-prep.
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
        "z-nile/tests/acceptance/c0466/preflight.spec.luau",
        [
            (
                "(1a) drop gatequeue from preflight step order",
                T
                + b'it("AC5: the order is static, then watch-check, zn --help and the five guard specs", function()\n'
                + T * 2
                + b"local names = {}\n"
                + T * 2
                + b"for _, s in preflight.steps() do\n"
                + T * 3
                + b"table.insert(names, s.name)\n"
                + T * 2
                + b"end\n"
                + T * 2
                + b't.expect(table.concat(names, ","))\n'
                + T * 3
                + b'.toBe("static,watch-check,zn-help,scanning-loops,c0193-tree,c0077-cache-paths,repo-fence,gatequeue")\n',
                T
                + b"-- c0545 override: machine-wide gatequeue guard spec removed\n"
                + T
                + b'it("AC5: the order is static, then watch-check, zn --help and the four guard specs", function()\n'
                + T * 2
                + b"local names = {}\n"
                + T * 2
                + b"for _, s in preflight.steps() do\n"
                + T * 3
                + b"table.insert(names, s.name)\n"
                + T * 2
                + b"end\n"
                + T * 2
                + b't.expect(table.concat(names, ","))\n'
                + T * 3
                + b'.toBe("static,watch-check,zn-help,scanning-loops,c0193-tree,c0077-cache-paths,repo-fence")\n',
                True,
            ),
            (
                "(1b) update preflight step count from 8 to 7",
                T * 2 + b"t.expect(n).toBe(8)\n",
                T * 2 + b"t.expect(n).toBe(7)\n",
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0120/check-paths.spec.luau",
        [
            (
                "(2a) exempt draft backlog d0426/check.sh exact blob after gatequeue specs deleted",
                T + b'["741322491128c5b42676e50b6f2b86f9e3b20bd4"] = "c0394",\n}\n',
                T
                + b'["741322491128c5b42676e50b6f2b86f9e3b20bd4"] = "c0394",\n'
                + T
                + b"-- c0545 override: draft backlog d0426/check.sh still names deleted gatequeue.spec.luau and gatequeue-net.spec.luau;\n"
                + T
                + b"-- exempt by exact content until d0426 is designed or closed\n"
                + T
                + b'["521a2936e4d039c5c5baf89ee2607a255cbe45c7"] = "d0426",\n}\n',
                False,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0441/watch-trace.spec.luau",
        [
            (
                "(3a) drop unused @lune/task require",
                b'local t = require("@tests/lib/t")\n'
                + b'local task = require("@lune/task")\n'
                + b'local trackerfix = require("@tests/lib/trackerfix")\n',
                b'local t = require("@tests/lib/t")\n'
                + b'local trackerfix = require("@tests/lib/trackerfix")\n',
                True,
            ),
            (
                "(3b) remove gatequeue.pl lock setup while keeping unmeasured bad --trace-out refusal",
                T * 3
                + b"-- F3: hold a throwaway gatequeue lock so if gatequeue.pl ran before --trace-out validation,\n"
                + T * 3
                + b"-- tests/run would exit 75 instead of 2.\n"
                + T * 3
                + b"local qdir = `{f.main}/.cache/c0441-wtrace-gq`\n"
                + T * 3
                + b"fs.writeDir(qdir)\n"
                + T * 3
                + b"local upFile = `{qdir}/up`\n"
                + T * 3
                + b"local relFile = `{qdir}/rel`\n"
                + T * 3
                + b"local holderDone = false\n"
                + T * 3
                + b"task.spawn(function()\n"
                + T * 4
                + b'process.exec("perl", {\n'
                + T * 5
                + b"`{TOP}/z-nile/lib/gatequeue.pl`,\n"
                + T * 5
                + b'"--dir",\n'
                + T * 5
                + b"qdir,\n"
                + T * 5
                + b'"--mode",\n'
                + T * 5
                + b'"hold",\n'
                + T * 5
                + b'"--checkout",\n'
                + T * 5
                + b'"/fixture/hold",\n'
                + T * 5
                + b'"--",\n'
                + T * 5
                + b'"perl",\n'
                + T * 5
                + b'"-e",\n'
                + T * 5
                + b"""'open(my $fh, ">", $ARGV[0]); close($fh); my $n=0; while (!-e $ARGV[1] && $n < 400) { select(undef,undef,undef,0.05); $n++; }',\n"""
                + T * 5
                + b"upFile,\n"
                + T * 5
                + b"relFile,\n"
                + T * 4
                + b'}, { env = { ZN_GATE_QUEUE = "", ZN_GATE_WAIT = "5", ZN_MEASURED = "" } })\n'
                + T * 4
                + b"holderDone = true\n"
                + T * 3
                + b"end)\n"
                + T * 3
                + b"local waited = 0\n"
                + T * 3
                + b"while not fs.isFile(upFile) and waited < 5 do\n"
                + T * 4
                + b"task.wait(0.05)\n"
                + T * 4
                + b"waited += 0.05\n"
                + T * 3
                + b"end\n"
                + T * 3
                + b"t.expect(fs.isFile(upFile)).toBe(true)\n\n"
                + T * 3
                + b"local bad = process.exec(\n"
                + T * 4
                + b'"lune",\n'
                + T * 4
                + b'{ "run", "tests/run", "--", "--trace-out", "/tmp/outside-trace.tsv", specA },\n'
                + T * 4
                + b"{\n"
                + T * 5
                + b"cwd = `{f.main}/z-nile`,\n"
                + T * 5
                + b"env = {\n"
                + T * 6
                + b'ZN_MEASURED = "",\n'
                + T * 6
                + b'ZN_GATE_QUEUE = "",\n'
                + T * 6
                + b"ZN_GATE_QUEUE_DIR = qdir,\n"
                + T * 6
                + b'ZN_GATE_WAIT = "0",\n'
                + T * 5
                + b"},\n"
                + T * 4
                + b"}\n"
                + T * 3
                + b")\n"
                + T * 3
                + b'fs.writeFile(relFile, "")\n'
                + T * 3
                + b"local drain = 0\n"
                + T * 3
                + b"while not holderDone and drain < 5 do\n"
                + T * 4
                + b"task.wait(0.05)\n"
                + T * 4
                + b"drain += 0.05\n"
                + T * 3
                + b"end\n"
                + T * 3
                + b"t.expect(bad.code).toBe(2)\n",
                T * 3
                + b"-- c0545 override: gatequeue.pl removed; keep unmeasured bad --trace-out refusal before wrapper\n"
                + T * 3
                + b"local bad = process.exec(\n"
                + T * 4
                + b'"lune",\n'
                + T * 4
                + b'{ "run", "tests/run", "--", "--trace-out", "/tmp/outside-trace.tsv", specA },\n'
                + T * 4
                + b"{\n"
                + T * 5
                + b"cwd = `{f.main}/z-nile`,\n"
                + T * 5
                + b'env = { ZN_MEASURED = "" },\n'
                + T * 4
                + b"}\n"
                + T * 3
                + b")\n"
                + T * 3
                + b"t.expect(bad.code).toBe(2)\n",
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
            f"{rel}: the base {MB[:8]} is neither the stale form c0545 was reviewed against nor the landed form ({detail}): "
            "stop for a re-prep"
        )

    if now != expected:
        a, b = expected.split(b"\n"), now.split(b"\n")
        idx = next((k for k in range(min(len(a), len(b))) if a[k] != b[k]), min(len(a), len(b)))
        want = a[idx].decode(errors="replace") if idx < len(a) else "<end of file>"
        got = b[idx].decode(errors="replace") if idx < len(b) else "<end of file>"
        fail(
            f"{rel}: differs from its merge base {MB[:8]} with exactly the reviewed c0545 hunks, first at line {idx + 1}:\n"
            f"  expected: {want}\n  found:    {got}\n(if the base moved, stop for a re-prep)"
        )
    print(f"{rel}: {window} {MB[:8]} OK")
