#!/usr/bin/env python3
# c0392 prep's mutation check of acceptance/narrow.py (AC1). Run from the top of a prototype checkout with c0392's
# change in place (c0210 done, the pre-ready tracker PR applied, lobby-start.spec removed, c0392's folder present),
# with nothing uncommitted:
#   ./zn run --time 300 -- python3 -I -u <this file>
# Each mutant changes the checkout's files, runs narrow.py, and is killed only when narrow.py exits 1 printing the
# expected words; the checkout is restored after each (git checkout of the tracked files it touched, removal of the
# files it added). Unmutated, narrow.py must pass first.
import pathlib, shutil, subprocess, sys

R = pathlib.Path.cwd()
C = R / "portal/tests/acceptance/c0210"
CHECK = R / ".trackers/portal/issues/done/c0210/check.sh"
NARROW = R / ".trackers/portal/issues/c0392/acceptance/narrow.py"


def edit(path, old, new):
    def f():
        t = path.read_bytes()
        assert t.count(old) == 1, f"{path}: {t.count(old)} matches"
        path.write_bytes(t.replace(old, new))
    return f


def add(path, data):
    def f():
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
    return f


GONE_TEXT = subprocess.run(["git", "cat-file", "blob", "fbc4a44437f58a06a55b4e113ee041a6d3fa4d42"], capture_output=True).stdout
BASE_CHECK = subprocess.run(["git", "cat-file", "blob", "0111de4a2c11ebbe044aae11734bd5cd0f575a33"], capture_output=True).stdout


def crlf():
    p = C / "overrides.patch"
    t = p.read_bytes()
    p.write_bytes(t.replace(b"\n", b"\r\n", 1))


MUTANTS = [
    ("N1", "an assertion deleted from games.spec", edit(C / "games.spec.luau", b'\t\t\t\tt.expect(game:GetAttribute("GamePlaceId")).toBe(nil)\n', b""), "games.spec.luau is blob"),
    ("N2", "a line joined onto the comment above it in way-back.spec", edit(C / "way-back.spec.luau", b"\n\tfor _, var in", b" for _, var in"), "way-back.spec.luau is blob"),
    ("N3", "`do return end` added to a build.spec case", edit(C / "build.spec.luau", b'it(`the {key} build`, function()\n', b'it(`the {key} build`, function()\n\t\tdo return end\n'), "build.spec.luau is blob"),
    ("N4", "one line ending of overrides.patch made CRLF", crlf, "overrides.patch is blob"),
    ("N5", "c0210's check.sh still runs AC11 (the pre-ready PR missing)", lambda: CHECK.write_bytes(BASE_CHECK), "pre-ready tracker PR is missing"),
    ("N6", "AC10 dropped from c0210's check.sh too", edit(CHECK, b'check "AC10: ', b'# check "AC10: '), "not 64800845"),
    ("N7", "lobby-start.spec left in the promoted folder", add(C / "lobby-start.spec.luau", GONE_TEXT), "is still there"),
    ("N8", "lobby-start.spec kept under another name", add(C / "lobby.spec.luau", GONE_TEXT), "not one of c0210's reviewed files"),
    ("N9", "a kept spec removed", lambda: (C / "build.spec.luau").unlink(), "build.spec.luau is missing"),
    ("N10", "another tests/ file names it", add(R / "portal/tests/unit/Nothing/nothing.luau", b"-- runs lobby-start.spec\n"), "names lobby-start"),
    ("N11", "a check.sh under a tracker runs it", edit(R / ".trackers/portal/issues/f0209/check.sh", b"\nfinish\n", b'\ncheck "X" lune run tests/run -- tests/acceptance/c0210/lobby-start.spec.luau\nfinish\n'), "names lobby-start.spec.luau"),
    ("N12", "c0210's sequestered acceptance folder left in done/", add(R / ".trackers/portal/issues/done/c0210/acceptance/build.spec.luau", b"x"), "acceptance exists"),
    ("N15", "a skill outside lessons/ names it", edit(R / "portal/skills/portal-test/SKILL.md", b"\n## Lessons\n", b"\nRun lobby-start.spec.\n\n## Lessons\n"), "names lobby-start"),
]

# AC1 must pass these: records may name the removed file (c0392 design review 001 F3)
PASSES = [
    ("N13", "a lesson file names lobby-start", add(R / "z-nile/skills/z-design/lessons/zz-c0392-probe.md", b"c0392 design review 001: lobby-start.spec removed\n")),
    ("N14", "a tracker document names lobby-start", add(R / ".trackers/portal/issues/c0392/zz-probe.md", b"lobby-start.spec.luau removed\n")),
]


def narrow():
    r = subprocess.run([sys.executable, "-I", str(NARROW), str(R)], capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def restore():
    subprocess.run(["git", "checkout", "--", "portal", ".trackers"], check=True)
    for extra in [
        R / "z-nile/skills/z-design/lessons/zz-c0392-probe.md",
        R / ".trackers/portal/issues/c0392/zz-probe.md",
        C / "lobby-start.spec.luau",
        C / "lobby.spec.luau",
        R / "portal/tests/unit/Nothing",
        R / ".trackers/portal/issues/done/c0210/acceptance",
    ]:
        if extra.is_dir():
            shutil.rmtree(extra)
        elif extra.exists():
            extra.unlink()


if subprocess.run(["git", "status", "--porcelain"], capture_output=True, text=True).stdout.strip():
    sys.exit("the tree has uncommitted or untracked changes")
code, out = narrow()
print(f"unmutated: exit {code} {out.strip()}")
if code != 0:
    sys.exit("narrow.py must pass unmutated")
failed = False
for name, what, apply, words in MUTANTS:
    try:
        apply()
        code, out = narrow()
    finally:
        restore()
    ok = code == 1 and words in out
    if not ok:
        failed = True
    verdict = "killed" if ok else "SURVIVED"
    print(f"{name} ({what}): {verdict}: {out.strip().splitlines()[0] if out.strip() else '(no output)'}")
for name, what, apply in PASSES:
    try:
        apply()
        code, out = narrow()
    finally:
        restore()
    ok = code == 0
    if not ok:
        failed = True
    verdict = "passes, as it must" if ok else "RED"
    print(f"{name} ({what}): {verdict}: {out.strip().splitlines()[0] if out.strip() else '(no output)'}")
if subprocess.run(["git", "status", "--porcelain"], capture_output=True, text=True).stdout.strip():
    sys.exit("the tree was left changed")
if failed:
    sys.exit(1)
