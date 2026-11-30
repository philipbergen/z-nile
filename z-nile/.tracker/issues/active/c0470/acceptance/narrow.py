# c0470 AC3: every one of the eight narrowed promoted specs equals its merge base (git merge-base HEAD
# <origin's main, read with git ls-remote>) with exactly the reviewed c0470 hunks applied, byte for byte,
# and c0278/readers.spec.luau equals its merge base byte for byte (untouched). Any deleted assertion,
# renamed case, changed exit expectation, added comment block or edit outside the reviewed hunks fails
# (lesson zz-test/narrowing-pins-the-whole-file).
#
# Each hunk uses an anchored substitution whose anchor count is asserted in the base first, so unrelated
# edits elsewhere in a file (c0161, c0282, c0455, c0468) move the base and the expected file together.
# A base where an anchor's count differs, or that already contains `-- c0470 override:`, is refused as
# stale: stop for a re-prep.
#
# Usage: python3 narrow.py <checkout> [--override <repo-rel-path>=<file>]...
# (--override is for prep's mutation check only; check.sh never passes it.)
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
        print(f"usage: {sys.argv[0]} <checkout> [--override <rel>=<path>]...")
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

SPECS = [
    (
        "z-nile/tests/acceptance/c0053/commands-claim.spec.luau",
        [
            (
                "c0240 path anchor",
                b"\t\tlocal c0240 = `{cap}/pickman/.tracker/issues/c0240/c0240.md`\n",
                1,
                b"\t\tlocal c0240 = `{cap}/pickman/.tracker/issues/c0240/c0240.md`\n"
                b"\t\t-- c0470 override: f0461 refuses the template's Overrides placeholder at status prepared\n"
                b'\t\tfs.writeFile(c0240, (string.gsub(fs.readFile(c0240), "\\nOverrides: [^\\n]*", "\\nOverrides: none", 1)))\n',
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0053/commands-prep.spec.luau",
        [
            (
                "ready() helper anchor",
                b"\t\t\tlocal function ready(path: string)\n"
                b'\t\t\t\tfs.writeFile(path, (string.gsub(fs.readFile(path), "design: draft", "design: ready")))\n'
                b"\t\t\tend\n",
                1,
                b"\t\t\tlocal function ready(path: string)\n"
                b"\t\t\t\t-- c0470 override: f0461 refuses the template's Overrides placeholder at status prepared\n"
                b'\t\t\t\tlocal text = (string.gsub(fs.readFile(path), "design: draft", "design: ready"))\n'
                b'\t\t\t\tfs.writeFile(path, (string.gsub(text, "\\nOverrides: [^\\n]*", "\\nOverrides: none", 1)))\n'
                b"\t\t\tend\n",
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0053/commands-start.spec.luau",
        [
            (
                "member stub anchor",
                b'\t\tlocal member = string.gsub(trackerfix.stub("c0240", "member", claim), "\\nraft: \\n", "\\nraft: R0001\\n")\n',
                1,
                b'\t\tlocal member = string.gsub(trackerfix.stub("c0240", "member", claim), "\\nraft: \\n", "\\nraft: R0001\\n")\n'
                b"\t\t-- c0470 override: f0461 refuses a ticket with no Regression guard at status prepared (guard against f0461's stub)\n"
                b'\t\tif not has(member, "## Regression guard") then\n'
                b'\t\t\tmember ..= "\\n## Regression guard\\nOverrides: none\\n"\n'
                b"\t\tend\n",
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0116/claims.spec.luau",
        [
            (
                "issue() helper anchor",
                b"local function issue(id: string, raft: string, extra: string?): string\n"
                b'\treturn `---\\nid: {id}\\ntype: chore\\ntitle: {id}\\nslug: {id}\\nraft: {raft}\\ndepends_on: []\\nemergent: false\\ndesign: ready\\ncreated: 2026-10-20\\nsize: 300\\n{extra or ""}status: {PREPARED}\\n---\\n\\n# {id}\\n`\n'
                b"end\n",
                1,
                b"local function issue(id: string, raft: string, extra: string?): string\n"
                b"\t-- c0470 override: f0461 checks Regression guard and Checked ACs against check.sh at status prepared\n"
                b'\treturn `---\\nid: {id}\\ntype: chore\\ntitle: {id}\\nslug: {id}\\nraft: {raft}\\ndepends_on: []\\nemergent: false\\ndesign: ready\\ncreated: 2026-10-20\\nsize: 300\\n{extra or ""}status: {PREPARED}\\n---\\n\\n# {id}\\n\\n## Regression guard\\nOverrides: none\\n\\n## Acceptance criteria\\n\\n### Checked\\n- AC1: ok\\n`\n'
                b"end\n",
            ),
            (
                "draft() helper anchor",
                b"local function draft(id: string): string\n"
                b'\treturn `---\\nid: {id}\\ntype: chore\\ntitle: {id}\\nslug: {id}\\nraft: \\ndepends_on: []\\nemergent: false\\ndesign: draft\\ncreated: 2026-10-20\\nstatus: new-amber-otter-lynx\\n---\\n\\n# {id}\\n`\n'
                b"end\n",
                1,
                b"local function draft(id: string): string\n"
                b"\t-- c0470 override: c0025 is stamped before c0026's cleared claim check at status RV prepared\n"
                b'\treturn `---\\nid: {id}\\ntype: chore\\ntitle: {id}\\nslug: {id}\\nraft: \\ndepends_on: []\\nemergent: false\\ndesign: draft\\ncreated: 2026-10-20\\nstatus: new-amber-otter-lynx\\n---\\n\\n# {id}\\n\\n## Regression guard\\nOverrides: none\\n\\n## Acceptance criteria\\n\\n### Checked\\n- AC1: ok\\n`\n'
                b"end\n",
            ),
            (
                "recontract check.sh anchor",
                b"\t\t\tif check then\n"
                b"\t\t\t\tfs.writeFile(\n"
                b"\t\t\t\t\t`{dir}/check.sh`,\n"
                b'\t\t\t\t\tfs.readFile(`{dir}/check.sh`) .. \'check "AC2: NEW CRITERION" true\\n\'\n'
                b"\t\t\t\t)\n"
                b"\t\t\tend\n",
                1,
                b"\t\t\tif check then\n"
                b"\t\t\t\t-- c0470 override: change only check.sh without adding an unmatched AC2 check line\n"
                b'\t\t\t\tfs.writeFile(`{dir}/check.sh`, fs.readFile(`{dir}/check.sh`) .. "# contract changed\\n")\n'
                b"\t\t\tend\n",
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0116/compact-record.spec.luau",
        [
            (
                "issue() helper anchor",
                b"local function issue(id: string, raft: string, mention: string?): string\n"
                b"\treturn `---\\nid: {id}\\ntype: chore\\ntitle: {id}\\nslug: s-{id}\\nraft: {raft}\\ndepends_on: []\\nemergent: false\\ndesign: ready\\ncreated: 2026-10-20\\nsize: 100\\nstatus: {PREPARED}\\n---\\n\\n# {id}\\n\\n## Design\\nSee {mention or id}.\\n`\n"
                b"end\n",
                1,
                b"local function issue(id: string, raft: string, mention: string?): string\n"
                b"\t-- c0470 override: f0461 checks Regression guard and Checked ACs against check.sh at status prepared\n"
                b"\treturn `---\\nid: {id}\\ntype: chore\\ntitle: {id}\\nslug: s-{id}\\nraft: {raft}\\ndepends_on: []\\nemergent: false\\ndesign: ready\\ncreated: 2026-10-20\\nsize: 100\\nstatus: {PREPARED}\\n---\\n\\n# {id}\\n\\n## Design\\nSee {mention or id}.\\n\\n## Regression guard\\nOverrides: none\\n\\n## Acceptance criteria\\n\\n### Checked\\n- AC1: ok\\n`\n"
                b"end\n",
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0116/issue-design.spec.luau",
        [
            (
                "readFile(path) anchor",
                b"\t\tlocal path = `{dir}/{id}.md`\n"
                b"\t\tlocal text = fs.readFile(path)\n",
                1,
                b"\t\tlocal path = `{dir}/{id}.md`\n"
                b"\t\tlocal text = fs.readFile(path)\n"
                b"\t\t-- c0470 override: f0461 refuses the template's Overrides placeholder at status prepared\n"
                b'\t\ttext = (string.gsub(text, "\\nOverrides: [^\\n]*", "\\nOverrides: none", 1))\n',
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0116/recombine.spec.luau",
        [
            (
                "issue() helper anchor",
                b"local function issue(id: string, kind: string, raft: string, extra: string?): string\n"
                b'\treturn `---\\nid: {id}\\ntype: {kind}\\ntitle: {id}\\nslug: {id}\\nraft: {raft}\\ndepends_on: []\\nemergent: false\\ndesign: ready\\ncreated: 2026-10-20\\nsize: 200\\n{extra or ""}status: {PREPARED}\\n---\\n\\n# {id}\\n`\n'
                b"end\n",
                1,
                b"local function issue(id: string, kind: string, raft: string, extra: string?): string\n"
                b"\t-- c0470 override: f0461 checks Regression guard and Checked ACs against check.sh at status prepared\n"
                b'\treturn `---\\nid: {id}\\ntype: {kind}\\ntitle: {id}\\nslug: {id}\\nraft: {raft}\\ndepends_on: []\\nemergent: false\\ndesign: ready\\ncreated: 2026-10-20\\nsize: 200\\n{extra or ""}status: {PREPARED}\\n---\\n\\n# {id}\\n\\n## Regression guard\\nOverrides: none\\n\\n## Acceptance criteria\\n\\n### Checked\\n- AC1: ok\\n`\n'
                b"end\n",
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/f0399/land.spec.luau",
        [
            (
                "CAPTURED anchor",
                b'\t"## Solution",\n'
                b'\t"Store the marker.",\n'
                b'\t"",\n'
                b'\t"## Acceptance criteria",\n',
                1,
                b'\t"## Solution",\n'
                b'\t"Store the marker.",\n'
                b'\t"",\n'
                b"\t-- c0470 override: f0461 refuses a ticket with no Regression guard at status prepared\n"
                b'\t"## Regression guard",\n'
                b'\t"Overrides: none",\n'
                b'\t"",\n'
                b'\t"## Acceptance criteria",\n',
            ),
        ],
    ),
]

UNTOUCHED = "z-nile/tests/acceptance/c0278/readers.spec.luau"


def first_diff(expected: bytes, now: bytes):
    a, b = expected.split(b"\n"), now.split(b"\n")
    idx = next((k for k in range(min(len(a), len(b))) if a[k] != b[k]), min(len(a), len(b)))
    want = a[idx].decode(errors="replace") if idx < len(a) else "<end of file>"
    got = b[idx].decode(errors="replace") if idx < len(b) else "<end of file>"
    return idx + 1, want, got


errors = []

for rel, hunks in SPECS:
    base = git("show", f"{MB}:{rel}")
    now = (OVERRIDES[rel] if rel in OVERRIDES else R / rel).read_bytes()
    stale = []
    if b"-- c0470 override:" in base:
        stale.append("the base already contains -- c0470 override:")
    for label, old, want_count, _new in hunks:
        c = base.count(old)
        if c != want_count:
            stale.append(f"{label} occurs {c} times, expected {want_count}")
    if stale:
        errors.append(
            f"{rel}: the base {MB[:8]} is not the stale form c0470 was reviewed against "
            f"({'; '.join(stale)}): stop for a re-prep"
        )
        continue
    expected = base
    for _label, old, _want_count, new in hunks:
        expected = expected.replace(old, new)
    if now != expected:
        line_no, want, got = first_diff(expected, now)
        errors.append(
            f"{rel}: differs from its merge base {MB[:8]} with exactly the c0470 hunks, first at line {line_no}:\n"
            f"  expected: {want}\n  found:    {got}\n(apply experiments/prototype.patch exactly; if the base moved, stop for a re-prep)"
        )

readers_base = git("show", f"{MB}:{UNTOUCHED}")
readers_now = (OVERRIDES[UNTOUCHED] if UNTOUCHED in OVERRIDES else R / UNTOUCHED).read_bytes()
if readers_now != readers_base:
    line_no, want, got = first_diff(readers_base, readers_now)
    errors.append(
        f"{UNTOUCHED}: must stay untouched (Non-goals), differs from merge base {MB[:8]} at line {line_no}:\n"
        f"  expected: {want}\n  found:    {got}"
    )

if errors:
    fail("\n".join(errors))

print(f"all 8 narrowed specs match merge base {MB[:8]} + reviewed c0470 hunks, and {UNTOUCHED} is untouched")
