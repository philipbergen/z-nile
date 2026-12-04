"""c0457 prototype and mutation check, in a fixture (never the real checkout).

Run (prep mode): ./zn run --time 600 -- python3 .trackers/z-nile/issues/c0457/experiments/mutants.py [<boilerplate.spec path>]
Run (executor, --moved): ./zn run --time 600 -- python3 .trackers/z-nile/issues/active/c0457/experiments/mutants.py --moved [<spec path>]
  --moved is for the executor, after the skill move is committed: it refuses a dirty worktree, does no move (the
  archived HEAD already holds the executor's own edits), and runs the baseline and M1 to M9 on it.

Builds `.cache/c0457-mutants-<pid>/` under the repository's top: `git archive HEAD` of the checkout, its own git
repository (one commit as c0457@example.invalid), and the acceptance spec copied in. Then, inside the fixture only:
  1. in prep mode: moves the identical Headless paragraph from z-design into zz-rules before `## Lessons` (fixing
     the two self-references: `as this skill says` -> `as the skill of your step says`, `(zz-rules skill, Dispatch)`
     -> `(the Dispatch section above)`), and replaces the 25 other non-alias skills' `## Lessons` bodies and the 4
     dispatch-step skills' `## Headless` bodies with the two exact pointer lines;
  2. runs `boilerplate.spec.luau` (must pass), then applies each mutant M1..M9 alone and asserts the named AC case
     fails on an assertion.
Exit codes: 0 baseline passed and every mutant killed; 1 spec defect (baseline failed, or a mutant survived, or in
prep mode a mutant anchor never matched); 2 setup/refusal error (check did not run); 3 --moved anchor missing.
"""
import glob
import os
import shutil
import subprocess
import sys


class Refused(Exception):
    """The check did not run (a refusal or a setup failure): exit 2, never a verdict on the spec."""


TOP = FIX = ""
MOVED = "--moved" in sys.argv
BASELINE_ONLY = "--baseline" in sys.argv
ARGS = [a for a in sys.argv[1:] if a not in ("--moved", "--baseline")]
HERE = os.path.dirname(os.path.abspath(__file__))
SPEC_SRC = ARGS[0] if ARGS else os.path.join(HERE, "..", "acceptance", "boilerplate.spec.luau")
REL_SPEC = "../.trackers/z-nile/issues/c0457/acceptance/boilerplate.spec.luau"
LP = "Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it."
HP = "Read the `## Headless (under `./zn dispatch`)` section of `z-nile/skills/zz-rules/SKILL.md` and follow it before you do anything else in this step."
H = "## Headless (under `./zn dispatch`)"
RULES = "z-nile/skills/zz-rules/SKILL.md"


def sh(cmd, cwd, **kw):
    return subprocess.run(cmd, cwd=cwd, text=True, capture_output=True, **kw)


def guard():
    if not os.path.realpath(FIX).startswith(os.path.realpath(f"{TOP}/.cache/c0457-mutants-")):
        raise Refused("refusing: fixture outside .cache")


def sect(t, h):
    a = t.index("\n" + h + "\n")
    m = t.find("\n## ", a + 1)
    return a, (m if m != -1 else len(t))


def build_zz_rules_section():
    zd = open(f"{FIX}/z-nile/skills/z-design/SKILL.md").read()
    a, b = sect(zd, H)
    body = zd[a + len(H) + 2 : b].strip()
    body = body.replace("Record your spend as this skill says", "Record your spend as the skill of your step says", 1)
    body = body.replace("(zz-rules skill, Dispatch)", "(the Dispatch section above)", 1)
    return body


def move():
    section = build_zz_rules_section()
    for f in glob.glob(f"{FIX}/*/skills/*/SKILL.md"):
        t = open(f).read()
        if "\n## Lessons\n" not in t:
            continue
        rel = os.path.relpath(f, FIX)
        if rel == RULES:
            i = t.index("\n## Lessons\n")
            t = t[:i] + "\n" + H + "\n" + section + "\n" + t[i:]
        else:
            a, b = sect(t, "## Lessons")
            t = t[:a] + "\n## Lessons\n" + LP + "\n" + t[b:]
            if "\n" + H + "\n" in t:
                a, b = sect(t, H)
                t = t[:a] + "\n" + H + "\n" + HP + "\n" + t[b:]
        open(f, "w").write(t)


def run_spec():
    try:
        r = sh(["lune", "run", "tests/run", "--", REL_SPEC], f"{FIX}/z-nile", timeout=900)
        out = r.stdout + r.stderr
    except subprocess.TimeoutExpired as e:
        out = "TIMEOUT " + str(e.stdout or "")[-600:] + str(e.stderr or "")[-600:]
        print(out, flush=True)
    return [l for l in out.splitlines() if l.startswith("FAIL")], out


def mutant(name, path, fn, case):
    full = f"{FIX}/{path}"
    guard()
    before = open(full).read()
    after = fn(before)
    if after == before:
        print(f"{'ANCHOR MISSING' if MOVED else 'ERROR'} {name}: the replacement changed nothing (the mutant never applied)")
        return None
    open(full, "w").write(after)
    fails, _ = run_spec()
    open(full, "w").write(before)
    ok = len(fails) == 1 and case in fails[0]
    print(("killed " if ok else "SURVIVED/WRONG ") + name + " -> " + "; ".join(f[-90:] for f in fails))
    return ok


def main():
    guard()
    if MOVED and sh(["git", "status", "--porcelain"], TOP).stdout.strip():
        raise Refused("refusing --moved: the worktree is not clean (commit steps 2 and 3 first)")
    os.makedirs(FIX)
    try:
        arch = subprocess.Popen(["git", "archive", "HEAD"], cwd=TOP, stdout=subprocess.PIPE)
        subprocess.check_call(["tar", "-x", "-C", FIX], stdin=arch.stdout)
        spec = SPEC_SRC
        if not os.path.exists(spec):
            spec = f"{TOP}/z-nile/tests/acceptance/c0457/boilerplate.spec.luau"
        dst = os.path.normpath(os.path.join(f"{FIX}/z-nile", REL_SPEC))
        os.makedirs(os.path.dirname(dst), exist_ok=True)
        shutil.copy(spec, dst)
        for cmd in (
            ["git", "init", "-q"],
            ["git", "add", "-A"],
            ["git", "-c", "user.name=c0457", "-c", "user.email=c0457@example.invalid", "commit", "-qm", "fixture"],
        ):
            sh(cmd, FIX).check_returncode()
        if not MOVED:
            move()
        fails, out = run_spec()
        print("baseline (the move on main):", "pass" if not fails and "0 failed" in out else fails)
        if fails or "0 failed" not in out:
            print(out)
            return 1
        if BASELINE_ONLY:
            return 0
        R = RULES
        ZT = "z-nile/skills/zz-test/SKILL.md"
        ZW = "z-nile/skills/z-work/SKILL.md"
        ZI = "z-nile/skills/z-idea/SKILL.md"
        ZD = "z-nile/skills/z-design/SKILL.md"
        cut = lambda t: t[: t.index("\n## Lessons\n")] + "\n## Lessons\n" + LP + "\n"
        oks = [
            mutant("M1 zz-rules' Lessons is the pointer", R, cut, "AC1"),
            mutant("M2 a skill keeps a second line", ZT, lambda t: t.replace(LP + "\n", LP + "\nSearch with `./zn lessons <terms>`.\n", 1), "AC2"),
            mutant("M3 Headless after Lessons", R, lambda t: (lambda a, b: t[:a] + t[b:] + t[a:b])(t.index("\n" + H), t.index("\n## Lessons\n")), "AC3"),
            mutant("M4 z-idea loses the heading", ZI, lambda t: t.replace("\n" + H + "\n", "\n", 1), "AC4"),
            mutant("M5 z-work gains a Headless pointer", ZW, lambda t: t.replace("\n## Lessons\n", "\n" + H + "\nx\n\n## Lessons\n", 1), "AC5"),
            mutant("M6 old self-reference left", R, lambda t: t.replace("as the skill of your step says", "as this skill says", 1), "AC3"),
            mutant("M7 old c0458 mode string left", R, lambda t: t.replace("--mode <design|raft|final>", "--mode <design|raft|code|stream>", 1), "AC3"),
            mutant("M8 an alias gains a section", "z-nile/skills/z-run/SKILL.md", lambda t: t + "\n## Lessons\nx\n", "AC5"),
            mutant("M9 the Headless text copied under another heading in z-design", ZD, lambda t: t + "\n## Dispatch notes\nNever decide what you would ask the user, and never guess a ruling.\n", "AC5"),
        ]
        if any(o is False for o in oks) or (not MOVED and any(o is None for o in oks)):
            return 1
        return 3 if any(o is None for o in oks) else 0
    finally:
        guard()
        shutil.rmtree(FIX, ignore_errors=True)


def guarded():
    global TOP, FIX
    try:
        TOP = subprocess.check_output(["git", "rev-parse", "--show-toplevel"], text=True, timeout=30).strip()
        FIX = f"{TOP}/.cache/c0457-mutants-{os.getpid()}"
        return main()
    except Exception as e:
        print(f"SETUP ERROR: {type(e).__name__}: {e}")
        return 2


sys.exit(guarded())
