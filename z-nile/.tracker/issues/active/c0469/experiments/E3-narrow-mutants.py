# Prep experiment E3: verify acceptance/narrow.py passes on the prototype (M0) and rejects every mutant on
# z-nile/tests/acceptance/c0458/walk.spec.luau (M1-M8), an already-narrowed base (M9), and a moved base with an extra
# "rafting" count (M10). Writes only under z-nile/.cache/c0469-mutants.
# Usage: python3 -I E3-narrow-mutants.py <proto-worktree> <narrow.py>
import pathlib
import shutil
import subprocess
import sys

PROTO = pathlib.Path(sys.argv[1]).resolve()
NARROW = pathlib.Path(sys.argv[2]).resolve()
CACHE = PROTO / "z-nile" / ".cache" / "c0469-mutants"
if CACHE.exists():
    shutil.rmtree(CACHE)
CACHE.mkdir(parents=True)

REL = "z-nile/tests/acceptance/c0458/walk.spec.luau"


def run_narrow(checkout: pathlib.Path, extra=None):
    cmd = ["python3", "-I", str(NARROW), str(checkout)] + (extra or [])
    return subprocess.run(cmd, capture_output=True, text=True)


def check(name: str, res: subprocess.CompletedProcess, want_ok: bool, want_substr: str):
    ok = res.returncode == 0
    out = (res.stdout + res.stderr).strip()
    if ok != want_ok or (want_substr and want_substr not in out):
        print(f"FAIL {name}: rc={res.returncode} want_ok={want_ok} want={want_substr!r}\n  out={out}")
        sys.exit(1)
    first_line = out.splitlines()[0] if out else ""
    print(f"PASS {name}: rc={res.returncode} ({first_line})")


# M0: exact prototype passes
check("M0 (prototype control)", run_narrow(PROTO), True, "matches merge base")


def mutate(name: str, fn, want_substr: str):
    src = (PROTO / REL).read_bytes()
    mut = fn(src)
    assert mut != src, f"{name}: mutant did not change {REL}"
    tmp = CACHE / (name.split()[0] + ".luau")
    tmp.write_bytes(mut)
    check(name, run_narrow(PROTO, ["--override", f"{REL}={tmp}"]), False, want_substr)


mutate(
    "M1 (AC5: drop untouched assertion)",
    lambda b: b.replace(b'\t\t\tt.expect(work.forRaft(raft("R0302", { trace = false })).action).toBe("trace")\n', b"", 1),
    "c0458/walk.spec.luau: differs",
)
mutate(
    "M2 (AC7: drop readycheck.reason assertion)",
    lambda b: b.replace(b"\t\t\tt.expect((readycheck.reason(r))).toBe(nil)\n", b"", 1),
    "c0458/walk.spec.luau: differs",
)
mutate(
    "M3 (AC7: add do return end)",
    lambda b: b.replace(
        b'\t\t\tlocal sized = work.decide({ rafts = {}, issues = { base }, session = "s" })\n',
        b'\t\t\tlocal sized = work.decide({ rafts = {}, issues = { base }, session = "s" })\n\t\t\tdo return end\n',
        1,
    ),
    "c0458/walk.spec.luau: differs",
)
mutate(
    "M4 (AC7: join assertion onto override comment above)",
    lambda b: b.replace(
        b'once f0464 retires default rafting\n\t\t\tt.expect(sized.action == "rafting"',
        b'once f0464 retires default rafting t.expect(sized.action == "rafting"',
        1,
    ),
    "c0458/walk.spec.luau: differs",
)
mutate(
    "M5 (AC9: block-comment untouched release assertions)",
    lambda b: b.replace(
        b'\t\t\tt.expect(d.action).toBe("release")\n',
        b'\t\t\t--[[\n\t\t\tt.expect(d.action).toBe("release")\n\t\t\t]]\n',
        1,
    ),
    "c0458/walk.spec.luau: differs",
)
mutate(
    "M6 (AC7: widen action check to also allow draft)",
    lambda b: b.replace(
        b't.expect(sized.action == "rafting" or sized.action == "ready").toBe(true)',
        b't.expect(sized.action == "rafting" or sized.action == "ready" or sized.action == "draft").toBe(true)',
        1,
    ),
    "c0458/walk.spec.luau: differs",
)
mutate(
    "M7 (line 1: CRLF line ending)",
    lambda b: b.replace(b"--!strict\n", b"--!strict\r\n", 1),
    "c0458/walk.spec.luau: differs",
)
mutate(
    "M8 (AC9: reword override comment)",
    lambda b: b.replace(
        b'-- c0469 override: accept replacement action "ready" alongside "rafting" once f0464 retires default rafting\n\t\t\tt.expect(again.action',
        b'-- c0469 override: accept ready alongside rafting\n\t\t\tt.expect(again.action',
        1,
    ),
    "c0458/walk.spec.luau: differs",
)


def make_repo(name: str, content: bytes) -> pathlib.Path:
    origin = CACHE / f"{name}-origin.git"
    work = CACHE / f"{name}-work"
    subprocess.run(["git", "init", "-q", "-b", "main", str(work)], check=True)
    dst = work / REL
    dst.parent.mkdir(parents=True, exist_ok=True)
    dst.write_bytes(content)
    subprocess.run(["git", "-C", str(work), "add", "-A"], check=True)
    subprocess.run(
        [
            "git",
            "-C",
            str(work),
            "-c",
            "user.name=c0469-mut",
            "-c",
            "user.email=c0469-mut@example.invalid",
            "commit",
            "-qm",
            name,
        ],
        check=True,
    )
    subprocess.run(["git", "clone", "--bare", "-q", str(work), str(origin)], check=True)
    subprocess.run(["git", "-C", str(work), "remote", "add", "origin", str(origin)], check=True)
    return work


# M9: stale base (origin's main already holds c0469's narrowed file)
m9_work = make_repo("m9", (PROTO / REL).read_bytes())
check("M9 (stale base already narrowed)", run_narrow(m9_work), False, "is not the stale form c0469 was reviewed against")

# M10: moved base (base gains an extra "rafting" occurrence)
base_bytes = subprocess.run(
    ["git", "-C", str(PROTO), "show", f"HEAD:{REL}"], capture_output=True, check=True
).stdout
m10_work = make_repo("m10", base_bytes + b'-- extra "rafting" mention\n')
check("M10 (moved base extra rafting count)", run_narrow(m10_work), False, '"rafting" occurs 3 times, expected 2')

shutil.rmtree(CACHE)
print("ALL 11 CHECKS (M0 + M1..M10) PASSED")
