# c0502 AC1/AC2:
#   - Default (AC1): the four narrowed promoted acceptance specs equal their merge base with origin's published main
#     (`git ls-remote origin refs/heads/main`, `git merge-base HEAD <tip>`) with exactly the reviewed c0502 hunks
#     applied, byte for byte, so any dropped assertion, comment-join, or `do return end` short-circuit is red
#     (lesson zz-test/narrowing-pins-the-whole-file).
#     Two windows (lesson z-design/exact-checks-compare-against-the-merge-base):
#       - stale base (before landing): each file in the merge base holds all old hunks and none of the new; the
#         working-tree file must equal the merge base with exactly the hunks applied.
#       - landed base (after landing on main): each file in the merge base already holds all new hunks and none
#         of the old; the working-tree file must equal that merge base unchanged.
#     Any other base (partial hunks, wrong anchor count) fails closed: stop for a re-prep.
#   - `--scope` (AC2): no promoted acceptance spec is deleted and no engine, Go wrapper, skill (outside lessons/),
#     README, AGENTS.md, or unrelated promoted acceptance spec is modified against the merge base.
#
# Usage: python3 -I narrow.py <checkout> [--scope] [--override <repo-rel-path>=<file-path>]
# (`--override` is for prep's mutation check only; check.sh never passes it.)
import pathlib
import re
import subprocess
import sys

R = pathlib.Path(sys.argv[1])
SCOPE_ONLY = False
OVERRIDES: dict[str, pathlib.Path] = {}
i = 2
while i < len(sys.argv):
    if sys.argv[i] == "--scope":
        SCOPE_ONLY = True
        i += 1
    elif sys.argv[i] == "--override" and i + 1 < len(sys.argv):
        rel, path = sys.argv[i + 1].split("=", 1)
        OVERRIDES[rel] = pathlib.Path(path)
        i += 2
    else:
        print(f"unknown argument: {sys.argv[i]}")
        sys.exit(2)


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
        "z-nile/tests/acceptance/f0399/docs.spec.luau",
        [
            (
                "(1a) drop retired z-ready no-approval sentence pin",
                T * 2 + b't.expect(has(y, "An approval is not needed to ready a raft: `./zn done` asks for it")).toBe(true)\n',
                T * 2 + b"-- c0502 override: drop pin of z-ready's retired sentence that no approval is needed to ready a raft\n",
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/f0399/land.spec.luau",
        [
            (
                "(2a) Fixture A unapproved/guess-changed ready tickets risk: easy",
                T + b'itemFiles(seed, "c0020", issue("c0020", "R0010", ""))\n'
                + T + b'itemFiles(seed, "c0025", issue("c0025", "R0010", "## Design\\none\\n"))\n'
                + T + b'itemFiles(seed, "c0030", issue("c0030", "R0020", ""))\n'
                + T + b'itemFiles(seed, "c0040", issue("c0040", "R0050", "## Design\\none\\n"))\n'
                + T + b'itemFiles(seed, "c0045", issue("c0045", "R0050", ""))\n',
                T + b"-- c0502 override: narrow unapproved and guess-changed ready fixture tickets to risk: easy\n"
                + T + b'itemFiles(seed, "c0020", issue("c0020", "R0010", "", "risk: easy\\n"))\n'
                + T + b'itemFiles(seed, "c0025", issue("c0025", "R0010", "## Design\\none\\n"))\n'
                + T + b'itemFiles(seed, "c0030", issue("c0030", "R0020", "", "risk: easy\\n"))\n'
                + T + b'itemFiles(seed, "c0040", issue("c0040", "R0050", "## Design\\none\\n"))\n'
                + T + b'itemFiles(seed, "c0045", issue("c0045", "R0050", "", "risk: easy\\n"))\n',
                True,
            ),
            (
                "(2b) Fixture B c0081 risk: easy so ready reaches guessed check",
                T * 2 + b'withReview(seed, "c0081", issue("c0081", "R0081", "") .. opened("G7"), ONE)\n',
                T * 2 + b"-- c0502 override: c0081 is unapproved at seed (Guessed bullet); risk: easy lets ready reach the guessed check\n"
                + T * 2 + b'withReview(seed, "c0081", issue("c0081", "R0081", "", "risk: easy\\n") .. opened("G7"), ONE)\n',
                True,
            ),
            (
                "(2c) Fixture C c0110 risk: easy so prepared c0110 stays pickable ahead of draft c0100",
                T * 4 + b'[`{ROOT}/issues/c0110/c0110.md`] = issue("c0110", "", "", "size: 300\\n"),\n',
                T * 4 + b"-- c0502 override: c0110 is unapproved; risk: easy keeps prepared c0110 pickable ahead of draft c0100\n"
                + T * 4 + b'[`{ROOT}/issues/c0110/c0110.md`] = issue("c0110", "", "", "size: 300\\nrisk: easy\\n"),\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/f0464/single.spec.luau",
        [
            (
                "(3a) require @znile/engine/contract",
                b'local lightready = require("@znile/engine/lightready")\n',
                b"-- c0502 override: approve normal/risky fixtures outside dispatch and use easy for the unapproved non-dispatch check\n"
                + b'local contract = require("@znile/engine/contract")\n'
                + b'local lightready = require("@znile/engine/lightready")\n',
                False,
            ),
            (
                "(3b) approvalFor helper and Ticket.approved in snapshot",
                b"type Ticket = { id: string, o: Opts, reviewed: boolean?, where: string? }\n"
                + b"local function snapshot(tickets: { Ticket }, extra: { [string]: string }?): ({ string }, (string) -> string?)\n"
                + T + b"local files: { [string]: string } = {}\n"
                + T + b"for _, tk in tickets do\n"
                + T * 2 + b"local dir = if tk.where then `{ROOT}/issues/{tk.where}/{tk.id}` else `{ROOT}/issues/{tk.id}`\n"
                + T * 2 + b"files[`{dir}/{tk.id}.md`] = doc(tk.id, tk.o)\n"
                + T * 2 + b"files[`{dir}/check.sh`] = CHECK\n"
                + T * 2 + b"if tk.reviewed ~= false then\n"
                + T * 3 + b"files[`{dir}/design-review-001.md`] = APPROVED\n"
                + T * 2 + b"end\n"
                + T + b"end\n",
                b"local function approvalFor(docText: string, checkText: string): string\n"
                + T + b"local parts = contract.build(docText, checkText, {}, nil)\n"
                + T + b'assert(parts, "fixture contract")\n'
                + T + b"return contract.render({\n"
                + T * 2 + b"{\n"
                + T * 3 + b'when = "2026-11-28T00:00:00Z",\n'
                + T * 3 + b'who = "fixture",\n'
                + T * 3 + b"hash = contract.hash(parts),\n"
                + T * 3 + b"parts = contract.partHashes(parts),\n"
                + T * 2 + b"},\n"
                + T + b"})\n"
                + b"end\n\n"
                + b"type Ticket = { id: string, o: Opts, reviewed: boolean?, where: string?, approved: boolean? }\n"
                + b"local function snapshot(tickets: { Ticket }, extra: { [string]: string }?): ({ string }, (string) -> string?)\n"
                + T + b"local files: { [string]: string } = {}\n"
                + T + b"for _, tk in tickets do\n"
                + T * 2 + b"local dir = if tk.where then `{ROOT}/issues/{tk.where}/{tk.id}` else `{ROOT}/issues/{tk.id}`\n"
                + T * 2 + b"local docText = doc(tk.id, tk.o)\n"
                + T * 2 + b"files[`{dir}/{tk.id}.md`] = docText\n"
                + T * 2 + b"files[`{dir}/check.sh`] = CHECK\n"
                + T * 2 + b"if tk.reviewed ~= false then\n"
                + T * 3 + b"files[`{dir}/design-review-001.md`] = APPROVED\n"
                + T * 2 + b"end\n"
                + T * 2 + b"if tk.approved then\n"
                + T * 3 + b"files[`{dir}/approval.md`] = approvalFor(docText, CHECK)\n"
                + T * 2 + b"end\n"
                + T + b"end\n",
                True,
            ),
            (
                "(3c) approve normal/risky fixtures in Case 1",
                T * 3 + b'for _, risk in { "normal", "risky" } do\n'
                + T * 4 + b'local got = check({ { id = "c0010", o = { risk = risk, note = false } } }, "c0010")\n'
                + T * 4 + b"t.expect(got.why).toBe(nil)\n"
                + T * 4 + b"t.expect(got.light).toBe(false)\n"
                + T * 4 + b"t.expect(got.lightWhy ~= nil).toBe(true)\n"
                + T * 3 + b"end\n"
                + T * 3 + b"-- no risk: line is normal\n"
                + T * 3 + b'local plain = check({ { id = "c0010", o = { note = false } } }, "c0010")\n'
                + T * 3 + b"t.expect(plain.why).toBe(nil)\n"
                + T * 3 + b"t.expect(plain.light).toBe(false)\n"
                + T * 3 + b"-- a landed dependency is met\n"
                + T * 3 + b"local landed = check({\n"
                + T * 4 + b'{ id = "c0010", o = { risk = "normal", deps = "c0009", note = false } },\n'
                + T * 4 + b'{ id = "c0009", o = { status = "done-quiet-copper-falcon" }, where = "done" },\n'
                + T * 3 + b'}, "c0010")\n',
                T * 3 + b'for _, risk in { "normal", "risky" } do\n'
                + T * 4 + b"local got =\n"
                + T * 5 + b'check({ { id = "c0010", o = { risk = risk, note = false }, approved = true } }, "c0010")\n'
                + T * 4 + b"t.expect(got.why).toBe(nil)\n"
                + T * 4 + b"t.expect(got.light).toBe(false)\n"
                + T * 4 + b"t.expect(got.lightWhy ~= nil).toBe(true)\n"
                + T * 3 + b"end\n"
                + T * 3 + b"-- no risk: line is normal\n"
                + T * 3 + b'local plain = check({ { id = "c0010", o = { note = false }, approved = true } }, "c0010")\n'
                + T * 3 + b"t.expect(plain.why).toBe(nil)\n"
                + T * 3 + b"t.expect(plain.light).toBe(false)\n"
                + T * 3 + b"-- a landed dependency is met\n"
                + T * 3 + b"local landed = check({\n"
                + T * 4 + b'{ id = "c0010", o = { risk = "normal", deps = "c0009", note = false }, approved = true },\n'
                + T * 4 + b'{ id = "c0009", o = { status = "done-quiet-copper-falcon" }, where = "done" },\n'
                + T * 3 + b'}, "c0010")\n',
                True,
            ),
            (
                "(3d) approve normal fixture c0013 in Case 2",
                T * 2 + b'local normal = check({ { id = "c0013", o = { risk = "normal" } } }, "c0013")\n',
                T * 2 + b'local normal = check({ { id = "c0013", o = { risk = "normal" }, approved = true } }, "c0013")\n',
                True,
            ),
            (
                "(3e) use easy ticket c0031 for unapproved non-dispatch check in Case 4",
                T * 2 + b'local tickets: { Ticket } = { { id = "c0030", o = { risk = "normal", note = false } } }\n'
                + T * 2 + b't.expect(check(tickets, "c0030", { dispatched = false }).why).toBe(nil)\n'
                + T * 2 + b'local d = check(tickets, "c0030", { dispatched = true })\n'
                + T * 2 + b't.expect(has(d.why, "c0030 has no approval")).toBe(true)\n'
                + T * 2 + b"-- the light ticket too: the dispatcher's rule is not the light path's\n"
                + T * 2 + b'local easy: { Ticket } = { { id = "c0031", o = { risk = "easy" }, reviewed = false } }\n'
                + T * 2 + b't.expect(has(check(easy, "c0031", { dispatched = true }).why, "c0031 has no approval")).toBe(true)\n',
                T * 2 + b'local tickets: { Ticket } = { { id = "c0030", o = { risk = "normal", note = false } } }\n'
                + T * 2 + b'local d = check(tickets, "c0030", { dispatched = true })\n'
                + T * 2 + b't.expect(has(d.why, "c0030 has no approval")).toBe(true)\n'
                + T * 2 + b"-- c0502 override: outside dispatch only easy tickets ready without approval; the dispatcher still refuses them\n"
                + T * 2 + b'local easy: { Ticket } = { { id = "c0031", o = { risk = "easy" }, reviewed = false } }\n'
                + T * 2 + b't.expect(check(easy, "c0031", { dispatched = false }).why).toBe(nil)\n'
                + T * 2 + b't.expect(has(check(easy, "c0031", { dispatched = true }).why, "c0031 has no approval")).toBe(true)\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/f0472/guards.spec.luau",
        [
            (
                "(4a) seal.stamp c0020 in R0052 setup",
                T * 3 + b'write(wtB, ".trackers/pickman/rafts/R0052/check.sh", RAFT_CHECK)\n'
                + T * 3 + b'git(wtB, { "add", "-A" })\n',
                T * 3 + b'write(wtB, ".trackers/pickman/rafts/R0052/check.sh", RAFT_CHECK)\n'
                + T * 3 + b"-- c0502 override: approve c0020 (risk: normal) so ready R0052 succeeds during salvage guard setup\n"
                + T * 3 + b'seal.stamp(wtB, "f0472-guards-refusals")\n'
                + T * 3 + b'git(wtB, { "add", "-A" })\n',
                True,
            ),
        ],
    ),
]

ALLOWED_PROMOTED = {rel for rel, _ in SPECS}

if SCOPE_ONLY:
    deleted = [
        line
        for line in git("diff", "--diff-filter=D", "--name-only", MB, "--", "z-nile/tests/acceptance")
        .decode()
        .splitlines()
        if line
    ]
    if deleted:
        fail("promoted acceptance spec(s) deleted:\n" + "\n".join(deleted))
    changed = [line for line in git("diff", "--name-only", MB).decode().splitlines() if line]
    bad = []
    for p in changed:
        if p in ("zn", "z-nile/README.md", "AGENTS.md"):
            bad.append(p)
        elif p.startswith("z-nile/engine/") or p.startswith("z-nile/go/"):
            bad.append(p)
        elif p.startswith("z-nile/skills/") and not re.match(r"^z-nile/skills/[^/]+/lessons/", p):
            bad.append(p)
        elif p.startswith("z-nile/tests/acceptance/"):
            if p not in ALLOWED_PROMOTED and not p.startswith("z-nile/tests/acceptance/c0502/"):
                bad.append(p)
    if bad:
        fail("out-of-scope file(s) modified against merge base " + MB[:8] + ":\n" + "\n".join(bad))
    print(f"scope clean against merge base {MB[:8]} (no deleted promoted specs, no engine/skill/unrelated edits)")
    sys.exit(0)

for rel, hunks in SPECS:
    try:
        base = git("show", f"{MB}:{rel}")
    except subprocess.CalledProcessError:
        fail(f"{rel} is not in the merge base {MB[:8]}")
    target_path = OVERRIDES.get(rel, R / rel)
    try:
        now = target_path.read_bytes()
    except OSError:
        fail(f"{rel} is missing from the checkout")

    old_counts = [base.count(o) for _, o, _, _ in hunks]
    new_counts = [base.count(n) for _, _, n, _ in hunks]
    stale_ok = all(c == 1 for c in old_counts) and all(c == 0 for c in new_counts)
    landed_ok = all(c == 1 for c in new_counts) and all(
        (old_counts[idx] == 0) for idx, (_, _, _, gone) in enumerate(hunks) if gone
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
            f"{rel}: the base {MB[:8]} is neither the stale form c0502 was reviewed against nor the landed form ({detail}): "
            "stop for a re-prep"
        )

    if now != expected:
        a, b = expected.split(b"\n"), now.split(b"\n")
        idx = next((k for k in range(min(len(a), len(b))) if a[k] != b[k]), min(len(a), len(b)))
        want = a[idx].decode(errors="replace") if idx < len(a) else "<end of file>"
        got = b[idx].decode(errors="replace") if idx < len(b) else "<end of file>"
        fail(
            f"{rel}: differs from its merge base {MB[:8]} with exactly the reviewed c0502 hunks, first at line {idx + 1}:\n"
            f"  expected: {want}\n  found:    {got}\n(apply experiments/prototype.patch exactly; if the base moved, stop for a re-prep)"
        )
    print(f"{rel}: {window} {MB[:8]} OK")
