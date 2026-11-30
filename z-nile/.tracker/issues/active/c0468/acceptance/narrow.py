# c0468 AC1: the seven promoted acceptance specs equal their merge base (git merge-base HEAD <origin's main, read
# with git ls-remote>) with exactly the reviewed c0468 narrowing hunks applied, byte for byte (read as bytes), so a
# deleted or added line anywhere (a `--[[`, a `do return end`, a rebinding, a dropped assertion, a reworded comment,
# a line joined onto a comment, or a changed line ending) is red (lesson zz-test/narrowing-pins-the-whole-file).
# Each hunk is applied by anchored substitution, each anchor's count asserted to be 1 in the base first, and a base
# that already holds a `c0468 override:` marker is refused: this check runs at `./zn finish` and `./zn done`, before
# the change lands (the base is origin's published main read with git ls-remote, so a moved local ref cannot turn the
# check green; zz-review/sequestration-reference-not-a-ref). Each path is spelled whole, so a compaction rewrites it.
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

SPECS = [
    (
        "z-nile/tests/acceptance/c0116/plan-cli.spec.luau",
        [
            (
                "EXPECTED table",
                b'local EXPECTED = {\n'
                b'\t"./zn new raft feature f0060 f0060 f0070 --project pickman",\n'
                b'\t"./zn fold R0030 d0010 d0020",\n'
                b'\t"./zn new raft chore c0040 c0040 --single --project pickman",\n'
                b'\t"./zn new raft chore c0100 c0100 --project pickman",\n'
                b'\t"./zn new raft chore c0080 c0080 c0090 --project z-nile",\n'
                b'\t"skip c0050: no size: (z-design records its estimate of changed lines)",\n'
                b"}\n",
                b"-- c0468 override: the default plan's commands are retired with the mandatory raft stage; keep candidate selection\n"
                b'local CANDIDATES = { "d0010", "d0020", "c0040", "c0050", "f0060", "f0070", "c0080", "c0090", "c0100" }\n'
                b'local EXCLUDED = { "c0110", "d0031", "d0032" }\n',
            ),
            (
                "prints plan case EXPECTED assertion",
                b'\t\tt.expect(string.split(out, "\\n")).toEqual(EXPECTED)\n',
                b"\t\t-- c0468 override: do not pin the retired default plan commands; keep candidate selection and read-only behaviour\n"
                b"\t\tfor _, id in CANDIDATES do\n"
                b"\t\t\tt.expect(string.find(out, id, 1, true) ~= nil).toBe(true)\n"
                b"\t\tend\n"
                b"\t\tfor _, id in EXCLUDED do\n"
                b"\t\t\tt.expect(string.find(out, id, 1, true) ~= nil).toBe(false)\n"
                b"\t\tend\n",
            ),
            (
                "--apply stops at first refusal case",
                b'\t\tlocal r = trackerfix.tr(f, W, { "raft-plan", "--apply" })\n'
                b"\t\tt.expect(r.ok).toBe(false)\n"
                b'\t\tt.expect(string.find(r.stderr, "R0030", 1, true) ~= nil).toBe(true)\n'
                b"\t\tlocal function raftOf(path: string): string?\n"
                b'\t\t\treturn string.match(fs.readFile(`{W}/{path}`), "\\nraft: (%S*)\\n")\n'
                b"\t\tend\n"
                b'\t\tt.expect(raftOf("pickman/.tracker/issues/f0060/f0060.md") ~= "").toBe(true) -- the first command ran\n'
                b'\t\tt.expect(raftOf("pickman/.tracker/issues/c0040/c0040.md")).toBe("") -- the commands after the refusal did not\n',
                b'\t\tlocal r = trackerfix.tr(f, W, { "raft-plan", "--apply" })\n'
                b"\t\t-- c0468 override: do not pin --apply running the retired default fold; keep R0030's claim and c0040 unrafted\n"
                b"\t\tif not r.ok then\n"
                b'\t\t\tt.expect(string.find(r.stderr, "R0030", 1, true) ~= nil).toBe(true)\n'
                b"\t\tend\n"
                b"\t\tt.expect(\n"
                b'\t\t\tstring.match(onOrigin("pickman/.tracker/rafts/R0030/R0030.md") or "", "\\nstatus: preparing%-")\n'
                b"\t\t\t\t~= nil\n"
                b"\t\t).toBe(true)\n"
                b"\t\tlocal function raftOf(path: string): string?\n"
                b'\t\t\treturn string.match(fs.readFile(`{W}/{path}`), "\\nraft: (%S*)\\n")\n'
                b"\t\tend\n"
                b'\t\tt.expect(raftOf("pickman/.tracker/issues/c0040/c0040.md")).toBe("")\n',
            ),
            (
                "--apply runs commands in a worktree case",
                b'\t\t\ttrOk(W, { "raft-plan", "--apply" })\n'
                b"\t\t\tt.expect(\n"
                b'\t\t\t\tstring.match(onOrigin("pickman/.tracker/rafts/R0030/R0030.md") or "", "\\nstatus: preparing%-")\n'
                b"\t\t\t\t\t~= nil\n"
                b"\t\t\t).toBe(true)\n"
                b"\t\t\tlocal function raftOf(path: string): string?\n"
                b'\t\t\t\treturn string.match(fs.readFile(`{W}/{path}`), "\\nraft: (%S*)\\n")\n'
                b"\t\t\tend\n"
                b'\t\t\tt.expect(raftOf("pickman/.tracker/issues/d0010/d0010.md")).toBe("R0030")\n'
                b'\t\t\tt.expect(raftOf("pickman/.tracker/issues/f0060/f0060.md"))\n'
                b'\t\t\t\t.toBe(raftOf("pickman/.tracker/issues/f0070/f0070.md"))\n'
                b'\t\t\tt.expect(raftOf("z-nile/.tracker/issues/c0080/c0080.md"))\n'
                b'\t\t\t\t.toBe(raftOf("z-nile/.tracker/issues/c0090/c0090.md"))\n'
                b'\t\t\tlocal solo = raftOf("pickman/.tracker/issues/c0040/c0040.md") :: string\n'
                b"\t\t\tt.expect(\n"
                b"\t\t\t\tstring.find(\n"
                b"\t\t\t\t\tfs.readFile(`{W}/pickman/.tracker/rafts/{solo}/{solo}.md`),\n"
                b'\t\t\t\t\t"\\nsingle: true\\n",\n'
                b"\t\t\t\t\t1,\n"
                b"\t\t\t\t\ttrue\n"
                b"\t\t\t\t) ~= nil\n"
                b"\t\t\t).toBe(true)\n"
                b'\t\t\tt.expect(fixture.git(W, { "status", "--porcelain" })).toBe("")\n'
                b'\t\t\tt.expect(trOk(W, { "raft-plan" })).toBe(EXPECTED[6])\n',
                b'\t\t\ttrOk(W, { "raft-plan", "--apply" })\n'
                b"\t\t\t-- c0468 override: do not pin --apply mutating rafts; keep clean worktree and skip-only output afterwards\n"
                b'\t\t\tt.expect(fixture.git(W, { "status", "--porcelain" })).toBe("")\n'
                b'\t\t\tlocal after = trOk(W, { "raft-plan" })\n'
                b'\t\t\tt.expect(string.find(after, "skip c0050:", 1, true) ~= nil).toBe(true)\n'
                b'\t\t\tfor _, line in string.split(after, "\\n") do\n'
                b'\t\t\t\tt.expect(string.sub(line, 1, 5)).toBe("skip ")\n'
                b"\t\t\tend\n",
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0116/issue-design.spec.luau",
        [
            (
                "ready refusal comment",
                b"\t\t-- once that lands, ready refuses the raftless issue and names z-raft\n",
                b"\t\t-- c0468 override: once that lands, the issue is prepared on origin/main with no raft (ready's z-raft refusal is retired)\n",
            ),
            (
                "ready refusal assertions",
                b'\t\tlocal ready = trackerfix.tr(f, f.main, { "ready", id })\n'
                b"\t\tt.expect(ready.ok).toBe(false)\n"
                b"\t\tt.expect(has(ready.stderr, `{id} has no raft: z-raft makes one`)).toBe(true)\n",
                b'\t\tt.expect(trackerfix.trOk(f, f.main, { "status", id })).toBe("prepared")\n'
                b"\t\tt.expect(\n"
                b'\t\t\tstring.match(fs.readFile(`{f.main}/pickman/.tracker/issues/{id}/{id}.md`), "\\nraft: *\\n") ~= nil\n'
                b"\t\t)\n"
                b"\t\t\t.toBe(true)\n",
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0116/docs.spec.luau",
        [
            (
                "z-design groups it later",
                b"\t\tat(\n"
                b"\t\t\ts,\n"
                b'\t\t\t"z-design makes no raft: it ends at a prepared issue with no raft, and z-raft groups it later.",\n'
                b"\t\t\tw\n"
                b"\t\t)\n",
                b"\t\t-- c0468 override: drop pins of the retired default z-raft handoff\n"
                b'\t\tat(s, "z-design makes no raft: it ends at a prepared issue with no raft", w)\n',
            ),
            (
                "z-design Size and solo",
                b'\t\tat(s, "- **Size and solo** (frontmatter, for z-raft): `size: <n>`", w)\n',
                b'\t\tat(s, "- **Size and solo** (frontmatter", w)\n'
                b'\t\tat(s, "`size: <n>`", w)\n',
            ),
            (
                "z-design Leave raft empty",
                b'\t\tat(s, "Leave `raft:` empty: z-raft writes it.", w)\n',
                b'\t\tat(s, "Leave `raft:` empty:", w)\n',
            ),
            (
                "z-design Next step",
                b'\t\tat(s, "- **Next step**: `/z-raft` (it groups prepared issues), then `/z-ready <R-id>`.", w)\n',
                b'\t\tat(s, "- **Next step**: ", w)\n',
            ),
            (
                "z-raft no-argument policy bullets",
                b'\t\t\tat(s, "- **No argument**: run `./zn raft-plan`.", w)\n'
                b'\t\t\tat(s, "one type per raft and one project per raft", w)\n'
                b'\t\t\tat(s, "never pulled in, and a `single: true` raft never takes another issue", w)\n'
                b"\t\t\tat(\n"
                b"\t\t\t\ts,\n"
                b'\t\t\t\t"defects fold into one open prepared defect raft (the lowest id that still fits), and chores fold the same way",\n'
                b"\t\t\t\tw\n"
                b"\t\t\t)\n"
                b'\t\t\tat(s, "features group only when they share a surface", w)\n'
                b'\t\t\tat(s, "an issue with no Touched modules shares nothing", w)\n'
                b"\t\t\tat(\n"
                b"\t\t\t\ts,\n"
                b'\t\t\t\t"a raft that would pass about 1,500 changed lines (the sum of its members\' `size:`) starts another",\n'
                b"\t\t\t\tw\n"
                b"\t\t\t)\n"
                b'\t\t\tat(s, "an issue estimated over that is a raft by itself and is never split", w)\n'
                b'\t\t\tat(s, "a `solo: true` issue is always a raft by itself", w)\n'
                b'\t\t\tat(s, "an issue with no `size:` is skipped and named", w)\n',
                b"\t\t\t-- c0468 override: drop pins of the retired no-argument default raft policy and raft-plan --apply run line\n"
                b'\t\t\tat(s, "- **No argument**: ", w)\n'
                b'\t\t\tat(s, "`./zn raft-plan`", w)\n',
            ),
            (
                "z-raft raft-plan --apply command entry",
                b'\t\t\t\t\t"`./zn raft-plan --apply`",\n',
                b"",
            ),
            (
                "z-raft open raft no size bullet",
                b"\t\t\tat(\n"
                b"\t\t\t\ts,\n"
                b'\t\t\t\t"an open raft with a member that has no `size:` takes nothing, because the cap can\'t be kept",\n'
                b"\t\t\t\tw\n"
                b"\t\t\t)\n",
                b"",
            ),
            (
                "zz-rules raftless issue and every raft",
                b'\t\tat(s, "a raftless issue goes to z-raft", w)\n'
                b'\t\tat(s, "z-raft makes every raft", w)\n',
                b"\t\t-- c0468 override: drop pins that every raftless issue goes to z-raft and z-raft makes every raft\n",
            ),
            (
                "z-ready stop for z-raft",
                b'\t\tat(ready, "If the issue has no raft, stop: z-raft makes one", "z-ready")\n',
                b"\t\t-- c0468 override: drop pin that z-ready stops on a raftless issue for z-raft\n",
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0117/dispatch.spec.luau",
        [
            (
                "step raft-plan c0010",
                b'\t\tt.expect(act(with({}))).toBe("step raft-plan c0010")\n',
                b"\t\t-- c0468 override: do not pin raft-plan as the first step for a prepared raftless issue; keep that it advances c0010\n"
                b"\t\tlocal first = dispatch.next(with({}))\n"
                b'\t\tt.expect(first.kind).toBe("step")\n'
                b'\t\tt.expect(first.target).toBe("c0010")\n',
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/f0399/pick.spec.luau",
        [
            (
                "tier-1 prepared rafting",
                b'\t\tt.expect(d3.action).toBe("rafting")\n'
                b'\t\tt.expect(has(d3.why, "./zn raft-plan --apply")).toBe(true)\n',
                b"\t\t-- c0468 override: do not pin issue-level rafting or raft-plan --apply; keep prepared ticket ahead of draft\n"
                b'\t\tt.expect(d3.action ~= "draft" and d3.action ~= "none").toBe(true)\n',
            ),
            (
                "unsized prepared fix",
                b"\t\t\t-- an unsized prepared issue: after an issue that can be rafted, before a draft\n"
                b'\t\t\tlocal unsized = prepared("c0031", { sized = false })\n'
                b'\t\t\tt.expect(decide({}, { unsized, prepared("c0035"), issue("c0020") }).ticket).toBe("c0035")\n'
                b'\t\t\tlocal f = decide({}, { unsized, issue("c0020") })\n'
                b'\t\t\tt.expect(f.ticket).toBe("c0031")\n'
                b'\t\t\tt.expect(f.action).toBe("fix")\n'
                b'\t\t\tt.expect(has(f.why, "c0031 is prepared with no size:")).toBe(true)\n',
                b"\t\t\t-- c0468 override: do not pin unsized fix for z-raft's cap; keep unsized prepared ticket ahead of draft\n"
                b'\t\t\tlocal unsized = prepared("c0031", { sized = false })\n'
                b'\t\t\tlocal f = decide({}, { unsized, issue("c0020") })\n'
                b'\t\t\tt.expect(f.ticket).toBe("c0031")\n'
                b'\t\t\tt.expect(f.action ~= "draft" and f.action ~= "none").toBe(true)\n',
            ),
            (
                "tier-2 prepared rafting without finished base",
                b'\t\tlocal designed = prepared("c0021", { status = "active", raft = "R0060" })\n'
                b'\t\tlocal toRaft = prepared("c0032", { deps = { "c0021" } })\n'
                b'\t\tlocal toDraft = issue("c0033", { deps = { "c0021" } })\n'
                b"\t\tlocal d1 = decide({}, { toDraft, toRaft, designed })\n"
                b'\t\tt.expect(d1.ticket).toBe("c0032")\n'
                b'\t\tt.expect(d1.action).toBe("rafting")\n',
                b"\t\t-- c0468 override: drop tier-2 issue rafting without a finished base raft; keep tier-2 draft on designed dep\n"
                b'\t\tlocal designed = prepared("c0021", { status = "active", raft = "R0060" })\n'
                b'\t\tlocal toDraft = issue("c0033", { deps = { "c0021" } })\n',
            ),
            (
                "named prepared issue rafting",
                b'\t\tt.expect(decide(rafts, all, "c0030").action).toBe("rafting")\n',
                b"\t\t-- c0468 override: do not pin issue-level rafting for a named prepared ticket; keep it advancing\n"
                b'\t\tlocal d3 = decide(rafts, all, "c0030")\n'
                b'\t\tt.expect(d3.ticket).toBe("c0030")\n'
                b'\t\tt.expect(d3.action ~= "draft" and d3.action ~= "none").toBe(true)\n',
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/f0399/land.spec.luau",
        [
            (
                "work next c0110 rafting",
                b'\t\t\tt.expect(has(expectOk(both, "work next"), "c0110: rafting - ")).toBe(true)\n',
                b"\t\t\t-- c0468 override: do not pin issue-level rafting; keep prepared c0110 picked ahead of draft c0100\n"
                b'\t\t\tlocal out = expectOk(both, "work next")\n'
                b'\t\t\tt.expect(has(out, "c0110: ")).toBe(true)\n'
                b'\t\t\tt.expect(has(out, "c0110: draft - ")).toBe(false)\n',
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/f0399/docs.spec.luau",
        [
            (
                "z-raft dependency folding sentence",
                b'\t\tt.expect(has(r, "goes into the raft of what it depends on")).toBe(true)\n',
                b"\t\t-- c0468 override: drop pin of z-raft's retired default dependency-folding sentence\n",
            ),
        ],
    ),
]

for rel, hunks in SPECS:
    base = git("show", f"{MB}:{rel}")
    stale = []
    if b"c0468 override:" in base:
        stale.append("the base already holds a c0468 override marker")
    for label, old, _new in hunks:
        n = base.count(old)
        if n != 1:
            stale.append(f"{label} occurs {n} times, expected 1")
    if stale:
        fail(
            f"{rel}: the base {MB[:8]} is not the stale form c0468 was reviewed against "
            f"({'; '.join(stale)}): this check runs at finish, before the change lands; stop for a re-prep"
        )
    expected = base
    for _label, old, new in hunks:
        expected = expected.replace(old, new, 1)
    now = (OVERRIDES[rel] if rel in OVERRIDES else R / rel).read_bytes()
    if now != expected:
        a, b = expected.split(b"\n"), now.split(b"\n")
        k = next((idx for idx in range(min(len(a), len(b))) if a[idx] != b[idx]), min(len(a), len(b)))
        want = a[k].decode(errors="replace") if k < len(a) else "<end of file>"
        got = b[k].decode(errors="replace") if k < len(b) else "<end of file>"
        fail(
            f"{rel}: differs from its merge base {MB[:8]} with exactly the reviewed c0468 hunks, first at line {k + 1}:\n"
            f"  expected: {want}\n  found:    {got}\n"
            "(apply experiments/prototype.patch exactly; if the base moved, stop for a re-prep)"
        )

print(f"all {len(SPECS)} promoted specs match merge base {MB[:8]} with exactly the reviewed c0468 hunks")
