# c0476 AC5:
#   - Default: the 8 narrowed promoted acceptance specs equal their merge base (`git merge-base origin/main HEAD`)
#     with exactly the reviewed c0476 hunks applied, byte for byte, and c0172/narrowed.spec.luau equals its merge
#     base with only the c0120/docs.spec.luau SHA-256 digest recomputed.
#     Handles both windows (lesson z-design/exact-checks-compare-against-the-merge-base):
#       - stale base (before landing): base holds all old hunks and none of the new; working tree must match
#         base with all hunks applied.
#       - landed base (after landing on main): base already holds all new hunks and none of the old; working tree
#         must match base unchanged.
#     Any other base fails closed (stop for a re-prep).
#   - `--scope`: enforces Non-goals 1-3 against the merge base: no promoted acceptance spec is deleted; no
#     unrelated promoted acceptance spec is modified; and no file under z-nile/engine/, z-nile/go/, zn,
#     .models.toml, z-nile/projects.toml, z-nile/skills/graduated.tsv, or z-nile/skills/z-design/checklists/
#     is modified.
#
# Read-only over the checkout. Usage: python3 -I narrow.py <checkout> [--scope]
import hashlib
import pathlib
import re
import subprocess
import sys

R = pathlib.Path(sys.argv[1])
SCOPE_ONLY = "--scope" in sys.argv[2:]


def git(*args: str) -> bytes:
    return subprocess.run(["git", "-C", str(R), *args], capture_output=True, check=True).stdout


def fail(msg: str) -> None:
    print(msg)
    sys.exit(1)


try:
    MB = git("merge-base", "origin/main", "HEAD").decode().strip()
except subprocess.CalledProcessError:
    fail("cannot compute git merge-base origin/main HEAD")

T = b"\t"

SPECS = [
    (
        "z-nile/tests/acceptance/c0111/skill-docs.spec.luau",
        [
            (
                "(1) drop duplicated AGENTS.md lesson-role pin",
                T * 3 + b'at(agents, "capture a new lesson as an issue")\n',
                T * 3 + b"-- c0476 override: AGENTS.md points to zz-rules for harvesting and filing\n"
                + T * 3 + b'at(agents, "z-nile/skills/zz-rules/SKILL.md")\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0115/docs.spec.luau",
        [
            (
                "(2) drop 17-row AGENTS.md skill table pins while keeping skill-dir and map pins",
                T * 3 + b"for _, n in ALL do\n"
                + T * 4 + b'at(agents, `| \\`{Z}/{n}/SKILL.md\\` |`, "AGENTS.md")\n'
                + T * 3 + b"end\n"
                + T * 3 + b'at(agents, "| `pickman/skills/pickman-arch/SKILL.md` |", "AGENTS.md")\n'
                + T * 3 + b'at(agents, "| `pickman/skills/pickman-test/SKILL.md` |", "AGENTS.md")\n',
                T * 3 + b"-- c0476 override: 17-row skill table removed from AGENTS.md; README is the map\n"
                + T * 3 + b'local readme = read("z-nile/README.md")\n'
                + T * 3 + b"for _, n in ALL do\n"
                + T * 4 + b'at(readme, `\\`{n}\\``, "z-nile/README.md")\n'
                + T * 3 + b"end\n"
                + T * 3 + b'at(agents, "`z-nile/skills/`", "AGENTS.md")\n'
                + T * 3 + b'at(agents, "`<project>/skills/`", "AGENTS.md")\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0116/docs.spec.luau",
        [
            (
                "(3) narrow AGENTS.md z-raft skill-table row pin to z-raft mention",
                T * 2 + b'at(read("AGENTS.md"), "| `z-nile/skills/z-raft/SKILL.md` |", "AGENTS.md")\n',
                T * 2 + b"-- c0476 override: 17-row skill table removed from AGENTS.md; z-raft stays named\n"
                + T * 2 + b'at(read("AGENTS.md"), "`z-raft`", "AGENTS.md")\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0117/docs.spec.luau",
        [
            (
                "(4) narrow AGENTS.md .cache/dispatch/ inventory pin to .cache/ summary",
                T * 2 + b'at(agents, "the dispatcher\'s run state in `.cache/dispatch/`", "AGENTS.md")\n',
                T * 2 + b"-- c0476 override: .cache/* directory inventory removed from AGENTS.md\n"
                + T * 2 + b'at(agents, "ignored state under `.cache/`", "AGENTS.md")\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0120/docs.spec.luau",
        [
            (
                "(5) narrow AGENTS.md pickman-arch table row pin to skills directory pointer",
                T * 2 + b'at(read("AGENTS.md"), "designing or writing anything in `pickman/src/`", "AGENTS.md")\n',
                T * 2 + b"-- c0476 override: 17-row skill table removed from AGENTS.md\n"
                + T * 2 + b'at(read("AGENTS.md"), "`<project>/skills/`", "AGENTS.md")\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0136/docs.spec.luau",
        [
            (
                "(6) narrow AGENTS.md duplicated harvest prose pins to zz-rules pointer",
                T * 3 + b'at(read("AGENTS.md"), "each under the step that erred")\n'
                + T * 3 + b'at(read("AGENTS.md"), "z-design, z-raft and zz-execute harvest")\n',
                T * 3 + b"-- c0476 override: duplicated harvest prose removed from AGENTS.md\n"
                + T * 3 + b'at(read("AGENTS.md"), "z-nile/skills/zz-rules/SKILL.md")\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0184/docs.spec.luau",
        [
            (
                "(7) drop AGENTS.md per-project skill table row pins while keeping README and home pins",
                T * 3 + b"-- every registered project but z-nile is named in a skills row of each\n"
                + T * 3 + b"for _, p in others() do\n"
                + T * 4 + b't.expect(line(agents, { "-arch/SKILL.md", `\\`{p.name}\\`` })).toBe(true)\n'
                + T * 4 + b"t.expect(line(readme, { `{p.name}-arch`, `{p.name}-test` })).toBe(true)\n"
                + T * 3 + b"end\n"
                + T * 3 + b't.expect(line(agents, { "pickman-arch/SKILL.md" })).toBe(true)\n',
                T * 3 + b"-- c0476 override: 17-row skill table removed from AGENTS.md; README keeps project rows\n"
                + T * 3 + b"for _, p in others() do\n"
                + T * 4 + b"t.expect(line(readme, { `{p.name}-arch`, `{p.name}-test` })).toBe(true)\n"
                + T * 3 + b"end\n"
                + T * 3 + b'at(agents, "`<project>/skills/`", "AGENTS.md")\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0455/docs.spec.luau",
        [
            (
                "(8) drop AGENTS.md duplicated one-off harvest prose pin while keeping README and probe pins",
                T * 2 + b't.expect(has(agents, "`one-off: <reason>` is the default entry")).toBe(true)\n',
                T * 2 + b"-- c0476 override: duplicated harvest prose removed from AGENTS.md\n"
                + T * 2 + b't.expect(has(agents, "z-nile/skills/zz-rules/SKILL.md")).toBe(true)\n',
                True,
            ),
        ],
    ),
]

NARROWED_PATH = "z-nile/tests/acceptance/c0172/narrowed.spec.luau"
ALLOWED_PROMOTED = {rel for rel, _ in SPECS} | {NARROWED_PATH}


def c0172_digest(raw: bytes) -> str:
    text = raw.decode("utf-8").replace("\r\n", "\n")
    text = re.sub(r"(?<![A-Za-z0-9_])[fdcR]\d+(?![A-Za-z0-9_])", "ID", text)
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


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
        if p in (
            "zn",
            ".models.toml",
            "z-nile/projects.toml",
            "z-nile/skills/graduated.tsv",
        ):
            bad.append(p)
        elif p.startswith("z-nile/engine/") or p.startswith("z-nile/go/"):
            bad.append(p)
        elif p.startswith("z-nile/skills/z-design/checklists/"):
            bad.append(p)
        elif re.match(r"^[^/]+/tests/acceptance/", p):
            if p not in ALLOWED_PROMOTED and not p.startswith("z-nile/tests/acceptance/c0476/"):
                bad.append(p)
    if bad:
        fail(f"out-of-scope file(s) modified against merge base {MB[:8]}:\n" + "\n".join(bad))
    print(f"scope clean against merge base {MB[:8]} (Non-goals 1-3 intact)")
    sys.exit(0)

# Verify the 8 narrowed promoted specs byte-for-byte against merge base
windows = set()
for rel, hunks in SPECS:
    try:
        base = git("show", f"{MB}:{rel}")
    except subprocess.CalledProcessError:
        fail(f"{rel} is not in merge base {MB[:8]}")
    try:
        now = (R / rel).read_bytes()
    except OSError:
        fail(f"{rel} is missing from checkout")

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
            f"{label}: {oc} old and {nc} new"
            for (label, _, _, _), oc, nc in zip(hunks, old_counts, new_counts)
        )
        fail(f"{rel}: merge base {MB[:8]} is neither stale nor landed ({detail}): stop for re-prep")
    windows.add(window)
    if now != expected:
        a, b = expected.split(b"\n"), now.split(b"\n")
        idx = next((k for k in range(min(len(a), len(b))) if a[k] != b[k]), min(len(a), len(b)))
        want = a[idx].decode(errors="replace") if idx < len(a) else "<end>"
        got = b[idx].decode(errors="replace") if idx < len(b) else "<end>"
        fail(
            f"{rel}: differs from {window} {MB[:8]} with c0476 hunks at line {idx + 1}:\n"
            f"  expected: {want}\n  found:    {got}"
        )
    print(f"{rel}: {window} {MB[:8]} OK")

# Verify c0172/narrowed.spec.luau changed by ONLY the c0120/docs.spec.luau SHA-256 digest
try:
    base_narrowed = git("show", f"{MB}:{NARROWED_PATH}").decode("utf-8")
except subprocess.CalledProcessError:
    fail(f"{NARROWED_PATH} is not in merge base {MB[:8]}")
now_narrowed = (R / NARROWED_PATH).read_text("utf-8")
m = re.search(r'"z-nile",\s*"c0120",\s*"docs\.spec\.luau",\s*"([0-9a-f]{64})"', base_narrowed)
if not m:
    fail(f"{NARROWED_PATH}: missing c0120/docs.spec.luau digest row")
want_digest = c0172_digest((R / "z-nile/tests/acceptance/c0120/docs.spec.luau").read_bytes())
expected_narrowed = base_narrowed[: m.start(1)] + want_digest + base_narrowed[m.end(1) :]
if now_narrowed != expected_narrowed:
    fail(f"{NARROWED_PATH}: not merge base with only c0120/docs.spec.luau digest ({want_digest}) recomputed")
print(f"{NARROWED_PATH}: c0120/docs.spec.luau digest {want_digest[:12]} OK")
