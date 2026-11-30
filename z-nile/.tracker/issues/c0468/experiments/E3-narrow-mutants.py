# Prep experiment E3: verify acceptance/narrow.py passes on the prototype (M0) and rejects every mutant across all
# seven narrowed files (M1-M11) plus an already-narrowed base (M12). Writes only under z-nile/.cache/c0468-mutants.
# Usage: python3 -I E3-narrow-mutants.py <proto-worktree> <narrow.py>
import pathlib
import shutil
import subprocess
import sys

PROTO = pathlib.Path(sys.argv[1]).resolve()
NARROW = pathlib.Path(sys.argv[2]).resolve()
CACHE = PROTO / "z-nile" / ".cache" / "c0468-mutants"
if CACHE.exists():
    shutil.rmtree(CACHE)
CACHE.mkdir(parents=True)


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
check("M0 (prototype control)", run_narrow(PROTO), True, "all 7 promoted specs match merge base")


def mutate(name: str, rel: str, fn, want_substr: str):
    src = (PROTO / rel).read_bytes()
    mut = fn(src)
    assert mut != src, f"{name}: mutant did not change {rel}"
    tmp = CACHE / (name.split()[0] + ".luau")
    tmp.write_bytes(mut)
    check(name, run_narrow(PROTO, ["--override", f"{rel}={tmp}"]), False, want_substr)


mutate(
    "M1 (plan-cli: drop assertion in untouched case)",
    "z-nile/tests/acceptance/c0116/plan-cli.spec.luau",
    lambda b: b.replace(b"\t\tt.expect(r.ok).toBe(false)\n", b"", 1),
    "c0116/plan-cli.spec.luau: differs",
)
mutate(
    "M2 (plan-cli: add do return end)",
    "z-nile/tests/acceptance/c0116/plan-cli.spec.luau",
    lambda b: b.replace(
        b'\t\tlocal out = trOk(f.main, { "raft-plan" })\n',
        b'\t\tlocal out = trOk(f.main, { "raft-plan" })\n\t\tdo return end\n',
        1,
    ),
    "c0116/plan-cli.spec.luau: differs",
)
mutate(
    "M3 (plan-cli: join line onto comment above)",
    "z-nile/tests/acceptance/c0116/plan-cli.spec.luau",
    lambda b: b.replace(
        b"keep candidate selection\nlocal CANDIDATES",
        b"keep candidate selection local CANDIDATES",
        1,
    ),
    "c0116/plan-cli.spec.luau: differs",
)
mutate(
    "M4 (issue-design: drop status prepared assertion)",
    "z-nile/tests/acceptance/c0116/issue-design.spec.luau",
    lambda b: b.replace(b'\t\tt.expect(trackerfix.trOk(f, f.main, { "status", id })).toBe("prepared")\n', b"", 1),
    "c0116/issue-design.spec.luau: differs",
)
mutate(
    "M5 (c0116/docs: drop untouched spend assertion)",
    "z-nile/tests/acceptance/c0116/docs.spec.luau",
    lambda b: b.replace(b'\t\tat(s, "`./zn spend <id> --phase prep`", w)\n', b"", 1),
    "c0116/docs.spec.luau: differs",
)
mutate(
    "M6 (c0116/docs: block-comment untouched assertions)",
    "z-nile/tests/acceptance/c0116/docs.spec.luau",
    lambda b: b.replace(
        b'\t\t\tat(s, "- **With arguments, it does what was asked**", w)\n',
        b'\t\t\t--[[\n\t\t\tat(s, "- **With arguments, it does what was asked**", w)\n\t\t\t]]\n',
        1,
    ),
    "c0116/docs.spec.luau: differs",
)
mutate(
    "M7 (c0117/dispatch: drop target assertion)",
    "z-nile/tests/acceptance/c0117/dispatch.spec.luau",
    lambda b: b.replace(b'\t\tt.expect(first.target).toBe("c0010")\n', b"", 1),
    "c0117/dispatch.spec.luau: differs",
)
mutate(
    "M8 (f0399/pick: drop untouched done assertion)",
    "z-nile/tests/acceptance/f0399/pick.spec.luau",
    lambda b: b.replace(b'\t\tt.expect(d1.action).toBe("done")\n', b"", 1),
    "f0399/pick.spec.luau: differs",
)
mutate(
    "M9 (f0399/land: drop not-draft assertion)",
    "z-nile/tests/acceptance/f0399/land.spec.luau",
    lambda b: b.replace(b'\t\t\tt.expect(has(out, "c0110: draft - ")).toBe(false)\n', b"", 1),
    "f0399/land.spec.luau: differs",
)
mutate(
    "M10 (f0399/docs: CRLF on line 1)",
    "z-nile/tests/acceptance/f0399/docs.spec.luau",
    lambda b: b.replace(b"--!strict\n", b"--!strict\r\n", 1),
    "f0399/docs.spec.luau: differs",
)
mutate(
    "M11 (f0399/docs: reword override comment)",
    "z-nile/tests/acceptance/f0399/docs.spec.luau",
    lambda b: b.replace(b"-- c0468 override: drop pin", b"-- c0468 override: removed pin", 1),
    "f0399/docs.spec.luau: differs",
)

# M12: stale base (origin's main already holds c0468's narrowed files)
m12_origin = CACHE / "m12-origin.git"
m12_work = CACHE / "m12-work"
subprocess.run(["git", "init", "-q", "-b", "main", str(m12_work)], check=True)
subprocess.run(["git", "-C", str(m12_work), "config", "user.name", "m12"], check=True)
subprocess.run(["git", "-C", str(m12_work), "config", "user.email", "m12@example.invalid"], check=True)
for rel in (
    "z-nile/tests/acceptance/c0116/plan-cli.spec.luau",
    "z-nile/tests/acceptance/c0116/issue-design.spec.luau",
    "z-nile/tests/acceptance/c0116/docs.spec.luau",
    "z-nile/tests/acceptance/c0117/dispatch.spec.luau",
    "z-nile/tests/acceptance/f0399/pick.spec.luau",
    "z-nile/tests/acceptance/f0399/land.spec.luau",
    "z-nile/tests/acceptance/f0399/docs.spec.luau",
):
    dst = m12_work / rel
    dst.parent.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(PROTO / rel, dst)
subprocess.run(["git", "-C", str(m12_work), "add", "-A"], check=True)
subprocess.run(["git", "-C", str(m12_work), "commit", "-qm", "already narrowed"], check=True)
subprocess.run(["git", "clone", "--bare", "-q", str(m12_work), str(m12_origin)], check=True)
subprocess.run(["git", "-C", str(m12_work), "remote", "add", "origin", str(m12_origin)], check=True)
check("M12 (stale base already narrowed)", run_narrow(m12_work), False, "is not the stale form c0468 was reviewed against")

shutil.rmtree(CACHE)
print("ALL 13 CHECKS (M0 + M1..M12) PASSED")
