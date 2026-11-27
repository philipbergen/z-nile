#!/usr/bin/env python3
"""Mutation check for f0169's acceptance specs in a throwaway clone under $TMPDIR.
Usage: python3 mutants.py <prep-worktree>
"""
import pathlib, shutil, subprocess, sys, tempfile

if len(sys.argv) != 2:
    sys.exit("usage: mutants.py <prep-worktree>")

wt = pathlib.Path(sys.argv[1]).resolve()
tmp_root = pathlib.Path(tempfile.gettempdir()).resolve()
clone = pathlib.Path(tempfile.mkdtemp(prefix="f0169-mutants-", dir=tmp_root)).resolve()
assert tmp_root in clone.parents, f"refused: {clone} is not under {tmp_root}"

try:
    subprocess.run(["git", "clone", "--no-hardlinks", "--quiet", str(wt), str(clone)], check=True)
    acc_dst = clone / "pickman/.tracker/issues/f0169/acceptance"
    acc_dst.mkdir(parents=True, exist_ok=True)
    for f in (wt / "pickman/.tracker/issues/f0169/acceptance").glob("*.spec.luau"):
        shutil.copy2(f, acc_dst / f.name)
    subprocess.run(
        ["git", "-C", str(clone), "apply", str(wt / "pickman/.tracker/issues/f0169/experiments/prototype.patch")],
        check=True,
    )
    subprocess.run(
        ["git", "-C", str(clone), "-c", "user.name=mutants", "-c", "user.email=mutants@example.invalid", "add", "-A"],
        check=True,
    )
    subprocess.run(
        ["git", "-C", str(clone), "-c", "user.name=mutants", "-c", "user.email=mutants@example.invalid", "commit", "-qm", "base"],
        check=True,
    )

    def run_specs(specs: list[str]) -> tuple[int, str]:
        p = subprocess.run(
            ["lune", "run", "tests/run", "--"] + specs,
            cwd=str(clone / "pickman"),
            text=True,
            capture_output=True,
        )
        return p.returncode, p.stdout + p.stderr

    def reset():
        subprocess.run(["git", "-C", str(clone), "checkout", "--", "."], check=True)

    all_specs = [
        ".tracker/issues/f0169/acceptance/live.spec.luau",
        ".tracker/issues/f0169/acceptance/runtime.spec.luau",
        ".tracker/issues/f0169/acceptance/workflow.spec.luau",
    ]
    rc, out = run_specs(all_specs)
    assert rc == 0, f"BASE FAILED:\n{out}"
    print("BASE: PASS")

    def edit_file(rel: str, old: str, new: str):
        p = clone / rel
        txt = p.read_text()
        assert old in txt, f"pattern not found in {rel}: {old!r}"
        p.write_text(txt.replace(old, new, 1))

    mutants = [
        ("L1_paidplay_test", [".tracker/issues/f0169/acceptance/live.spec.luau"],
         lambda: edit_file("pickman/scripts/lib/live.luau", '\t\tPaidPlay = "live",', '\t\tPaidPlay = "test",')),
        ("L2_allows_beta_universe", [".tracker/issues/f0169/acceptance/live.spec.luau"],
         lambda: edit_file("pickman/scripts/lib/live.luau", 'if betaUniverse ~= nil and betaUniverse ~= "" and tostring(uNum) == betaUniverse then', "if false then")),
        ("L3_allows_same_products", [".tracker/issues/f0169/acceptance/live.spec.luau"],
         lambda: edit_file("pickman/scripts/lib/live.luau", "if playProduct == continueProduct then", "if false then")),
        ("R1_skips_mode_check", [".tracker/issues/f0169/acceptance/runtime.spec.luau"],
         lambda: edit_file("pickman/tests/runtime/live/paid-play.luau", 'assert(mode == "live",', 'assert(true,')),
        ("R2_skips_receipts_check", [".tracker/issues/f0169/acceptance/runtime.spec.luau"],
         lambda: edit_file("pickman/tests/runtime/live/paid-play.luau", "\tReceipts.start() == false,", "\ttrue,")),
        ("W1_workflow_on_pr", [".tracker/issues/f0169/acceptance/workflow.spec.luau"],
         lambda: edit_file(".github/workflows/deploy-live.yml", "  workflow_dispatch: {}", "  workflow_dispatch: {}\n  pull_request: {}")),
    ]

    for name, specs, fn in mutants:
        fn()
        rc, out = run_specs(specs)
        reset()
        if rc == 0:
            sys.exit(f"SURVIVED: {name}")
        if "expected " not in out:
            sys.exit(f"ERROR (non-assertion): {name}\n{out}")
        print(f"KILLED: {name}")

    print(f"ALL {len(mutants)} MUTANTS KILLED ON ASSERTIONS")
finally:
    shutil.rmtree(clone, ignore_errors=True)
