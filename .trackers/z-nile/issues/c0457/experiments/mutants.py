"""c0457 prototype and mutation check, in a fixture (never the real checkout).

Run (prep mode): ./zn run --time 600 -- python3 z-nile/.tracker/issues/c0457/experiments/mutants.py [<boilerplate.spec path>]
Run (executor, --moved): ./zn run --time 600 -- python3 z-nile/.tracker/issues/c0457/experiments/mutants.py --moved [<spec path>]
  --moved is for the executor, after the move is committed: it refuses a dirty worktree, does no merge and no move (the
  archived HEAD already holds the executor's own section), runs the baseline and M1 to M10 on it. A mutant whose anchor
  string is not in the executor's wording (the replacement changes nothing) is reported as "ANCHOR MISSING" (exit 3, a line
  for the Verification log: compare with E2), not as a spec defect; only a baseline failure or a mutant that applies and
  survives is a spec defect (exit 1). Prep mode (no flag) is the prep's own check on origin/proto-c0252's text.

Builds `.cache/c0457-mutants-<pid>/` under the repository's top: `git archive HEAD` of the checkout, its own git
repository (one commit as c0457@example.invalid), the acceptance spec copied in. Then, inside the fixture only:
  1. the merged text: z-design, z-raft, z-code and z-idea's Headless sections are replaced by the item-steps text and the
     capture's text of origin/proto-c0252 (which carries c0250), as if c0250 and c0252 had landed;
  2. the move: the Lessons pointers, the Headless pointers and zz-rules' one section (a shared core, then an
     `In z-idea (a capture, no item to block): ...` paragraph and an `In z-design, z-raft and z-code: ...` paragraph);
  3. the spec must pass; then each mutant is applied alone, the named case must fail on an assertion, and a mutant whose
     replacement changes nothing is an error (exit 1), so a mutant that never applied is not read as one that survived.
Exit codes: 0 every mutant killed; 1 a spec defect (the baseline fails, or a mutant applied and survived); 2 the check did not
run (SETUP ERROR: a path, a missing heading, a crash: fix the command, it says nothing about the spec); 3 --moved anchors missing (in prep mode a mutant that never applies is exit 1).
Run it by the issue's folder as `./zn find c0457` prints it (after ready: z-nile/.tracker/issues/active/c0457/experiments/mutants.py).
Exits 0 when the spec passes on the move and every mutant fails its case; the fixture is removed at the end.
"""
import glob
import os
import shutil
import subprocess
import sys



class Refused(Exception):
    """The check did not run (a refusal or a setup failure): exit 2, never a verdict on the spec."""


TOP = FIX = ""  # set in guarded(), so a git failure is exit 2 too
MOVED = "--moved" in sys.argv
ARGS = [a for a in sys.argv[1:] if a != "--moved"]
# found from the script's own place: issues/c0457 in prep, issues/active/c0457 after ./zn ready (the promoted path is the fallback)
HERE = os.path.dirname(os.path.abspath(__file__))
SPEC_SRC = ARGS[0] if ARGS else os.path.join(HERE, "..", "acceptance", "boilerplate.spec.luau")
REL_SPEC = ".tracker/issues/c0457/acceptance/boilerplate.spec.luau"
LP = "Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it."
HP = "Read the `## Headless (under `./zn dispatch`)` section of `z-nile/skills/zz-rules/SKILL.md` and follow it before you do anything else in this step."
H = "## Headless (under `./zn dispatch`)"
RULES = "z-nile/skills/zz-rules/SKILL.md"


def sh(cmd, cwd, **kw):
    return subprocess.run(cmd, cwd=cwd, text=True, capture_output=True, **kw)


def guard():
    # every write below happens under FIX; refuse to go on when the fixture is not inside the repository's .cache
    if not os.path.realpath(FIX).startswith(os.path.realpath(f"{TOP}/.cache/c0457-mutants-")):
        raise Refused("refusing: fixture outside .cache")


def sect(t, h):
    a = t.index("\n" + h + "\n")
    m = t.find("\n## ", a + 1)
    return a, (m if m != -1 else len(t))


def proto_section(skill):
    out = subprocess.check_output(["git", "show", f"origin/proto-c0252:z-nile/skills/{skill}/SKILL.md"], cwd=TOP, text=True)
    a, b = sect(out, H)
    return out[a + len(H) + 2 : b].strip()


def between(t, start, end):
    i = t.index(start)
    return t[i : t.index(end, i)]


def build_zz_rules_section():
    item = proto_section("z-design")  # the item steps' text after c0250 and c0252
    cap = proto_section("z-ticket")  # the capture's text
    core = (
        "When `ZN_DISPATCH=1` is set you run headless and unattended, with the agent's own GitHub credential, and nobody "
        "answers a question. Never decide what you would ask the user, and never guess a ruling. "
        + between(item, "`./zn land`, `status`", "Record your spend as this skill says")  # includes the two "here" sentences
        + between(item, "Record your spend as this skill says", "(zz-rules skill, Dispatch)")
        .replace("as this skill says", "as the skill of your step says")
        + "(the Dispatch section above)"
        + item[item.index("(zz-rules skill, Dispatch)") + len("(zz-rules skill, Dispatch)") :]
    )
    capture = "In z-idea (a capture, no item to block): " + between(cap, "A scope change or a missing credential:", "`./zn land`, `status`")
    items = (
        "In z-design, z-raft and z-code: "
        + between(item, "A scope change or a missing credential, or", "`./zn land`, `status`")
    )
    return f"{core}\n\n{capture.strip()}\n\n{items.strip()}"


def move():
    section = build_zz_rules_section()
    # the merged text: the four step skills carry the post-c0250 and post-c0252 sections before the move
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
        r = sh(["lune", "run", "tests/run", "--", REL_SPEC], f"{FIX}/z-nile", timeout=240)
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
        if not os.path.exists(spec):  # promoted by the executor
            spec = f"{TOP}/z-nile/tests/acceptance/c0457/boilerplate.spec.luau"
        os.makedirs(os.path.dirname(f"{FIX}/z-nile/{REL_SPEC}"), exist_ok=True)
        shutil.copy(spec, f"{FIX}/z-nile/{REL_SPEC}")
        for cmd in (["git", "init", "-q"], ["git", "add", "-A"],
                    ["git", "-c", "user.name=c0457", "-c", "user.email=c0457@example.invalid", "commit", "-qm", "fixture"]):
            sh(cmd, FIX).check_returncode()
        if not MOVED:
            # the merged text first: z-design, z-raft, z-code get the item steps' section, z-idea the capture's
            item, cap = proto_section("z-design"), proto_section("z-ticket")
            for name, text in (("z-design", item), ("z-raft", item), ("z-code", item), ("z-idea", cap)):
                f = f"{FIX}/z-nile/skills/{name}/SKILL.md"
                t = open(f).read()
                a, b = sect(t, H)
                open(f, "w").write(t[:a] + "\n" + H + "\n" + text + "\n" + t[b:])
            move()
        fails, out = run_spec()
        print("baseline (the move on the merged text):", "pass" if not fails and "0 failed" in out else fails)
        if fails or "0 failed" not in out:
            return 1
        R, ZT, ZW, ZI = RULES, "z-nile/skills/zz-test/SKILL.md", "z-nile/skills/z-work/SKILL.md", "z-nile/skills/z-idea/SKILL.md"
        ZD = "z-nile/skills/z-design/SKILL.md"
        cut = lambda t: t[: t.index("\n## Lessons\n")] + "\n## Lessons\n" + LP + "\n"
        oks = [
            mutant("M1 zz-rules' Lessons is the pointer", R, cut, "AC1"),
            mutant("M2 a skill keeps a second line", ZT, lambda t: t.replace(LP + "\n", LP + "\nSearch with `./zn lessons <terms>`.\n", 1), "AC2"),
            mutant("M3 Headless after Lessons", R, lambda t: (lambda a, b: t[:a] + t[b:] + t[a:b])(t.index("\n" + H), t.index("\n## Lessons\n")), "AC3"),
            mutant("M4 z-idea loses the heading", ZI, lambda t: t.replace("\n" + H + "\n", "\n", 1), "AC4"),
            mutant("M5 z-work gains a Headless pointer", ZW, lambda t: t.replace("\n## Lessons\n", "\n" + H + "\nx\n\n## Lessons\n", 1), "AC5"),
            mutant("M6 old self-reference left", R, lambda t: t.replace("as the skill of your step says", "as this skill says", 1), "AC3"),
            mutant("M7 the z-idea paragraph dropped", R, lambda t: t.replace("In z-idea (a capture, no item to block): ", "", 1), "AC3"),
            mutant("M8 an alias gains a section", "z-nile/skills/z-run/SKILL.md", lambda t: t + "\n## Lessons\nx\n", "AC5"),
            mutant("M9 c0250's layers-below sentence lost", R, lambda t: t.replace("the dispatcher lands the layers below (c0252)", "the dispatcher lands", 1), "AC3"),
            mutant("M10 the Headless text copied under another heading in z-design", ZD, lambda t: t + "\n## Dispatch notes\nNever decide what you would ask the user, and never guess a ruling.\n", "AC5"),
        ]
        if any(o is False for o in oks) or (not MOVED and any(o is None for o in oks)):
            return 1  # a spec defect: a mutant survived (in prep mode a mutant that never applied is the prep's own defect)
        return 3 if any(o is None for o in oks) else 0  # 3: --moved anchors missing, for the Verification log
    finally:
        guard()
        shutil.rmtree(FIX, ignore_errors=True)


def guarded():
    global TOP, FIX
    try:
        TOP = subprocess.check_output(["git", "rev-parse", "--show-toplevel"], text=True, timeout=30).strip()
        FIX = f"{TOP}/.cache/c0457-mutants-{os.getpid()}"
        return main()
    except Exception as e:  # the check could not run: never read as a verdict on the spec
        print(f"SETUP ERROR: {type(e).__name__}: {e}")
        return 2


sys.exit(guarded())
