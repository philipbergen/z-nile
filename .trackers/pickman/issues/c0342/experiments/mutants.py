#!/usr/bin/env python3
"""Mutation check for c0342 (Speeds spec ramp cleanup).

Clones the worktree with --no-hardlinks into a temp dir, applies prototype.patch,
verifies AC1-AC3 pass on the baseline, then verifies every mutant is killed on
an assertion failure (never a crash or syntax error).
"""
import hashlib
import os
import re
import shutil
import subprocess
import sys
import tempfile

WT = os.path.abspath(os.path.join(os.path.dirname(__file__), "../../../../.."))
PATCH = os.path.join(os.path.dirname(__file__), "prototype.patch")
SPEEDS_REL = "pickman/tests/acceptance/f0125/speeds.spec.luau"
NARROWED_REL = "pickman/tests/acceptance/c0177/narrowed.spec.luau"


def exact(text: str) -> str:
    text = text.replace("\r\n", "\n")
    return re.sub(r"(?<![A-Za-z0-9_])[fdcR]\d+(?![A-Za-z0-9_])", "ID", text)


def sha(text: str) -> str:
    return hashlib.sha256(exact(text).encode("utf-8")).hexdigest()


def run_ac(repo: str, all_specs: bool = False) -> tuple[bool, str]:
    pickman = os.path.join(repo, "pickman")
    cmd = ["lune", "run", "tests/run", "--", "../.trackers/pickman/issues/c0342/acceptance/cleaned.spec.luau"]
    if all_specs:
        cmd.extend([
            "tests/acceptance/f0125/speeds.spec.luau",
            "tests/acceptance/c0177/narrowed.spec.luau",
        ])
    p = subprocess.run(cmd, cwd=pickman, capture_output=True, text=True)
    return p.returncode == 0, p.stdout + p.stderr


def main() -> int:
    with tempfile.TemporaryDirectory(prefix="c0342-mutants-") as td:
        subprocess.run(
            ["git", "clone", "--no-hardlinks", WT, td],
            check=True,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        subprocess.run(["git", "apply", PATCH], cwd=td, check=True)
        shutil.copy2(
            os.path.join(WT, ".trackers/pickman/issues/c0342/acceptance/cleaned.spec.luau"),
            os.path.join(td, ".trackers/pickman/issues/c0342/acceptance/cleaned.spec.luau"),
        )

        ok, out = run_ac(td, all_specs=True)
        if not ok:
            print("BASELINE FAILED:\n" + out)
            return 1
        print("BASELINE: PASS (AC1, AC2, AC3)")

        speeds_path = os.path.join(td, SPEEDS_REL)
        narrowed_path = os.path.join(td, NARROWED_REL)
        with open(speeds_path) as f:
            base_speeds = f.read()
        with open(narrowed_path) as f:
            base_narrowed = f.read()
        base_sha = sha(base_speeds)

        def write_speeds_and_resign(new_speeds: str) -> None:
            """Even if an executor recomputes PIN.sha in c0177/narrowed.spec.luau, cleaned.spec must kill it."""
            assert new_speeds != base_speeds, "mutant was a no-op on speeds.spec.luau"
            with open(speeds_path, "w") as f:
                f.write(new_speeds)
            with open(narrowed_path, "w") as f:
                f.write(base_narrowed.replace(base_sha, sha(new_speeds), 1))

        def write_narrowed(new_narrowed: str) -> None:
            assert new_narrowed != base_narrowed, "mutant was a no-op on narrowed.spec.luau"
            with open(narrowed_path, "w") as f:
                f.write(new_narrowed)

        def restore() -> None:
            with open(speeds_path, "w") as f:
                f.write(base_speeds)
            with open(narrowed_path, "w") as f:
                f.write(base_narrowed)

        mutants = [
            (
                "M1_keep_any_ramp",
                lambda: write_speeds_and_resign(
                    base_speeds.replace("\tlocal ramp = c.ramp\n", "\tlocal ramp = (c :: any).ramp\n", 1)
                ),
            ),
            (
                "M2_keep_ghostRate_fallback",
                lambda: write_speeds_and_resign(
                    base_speeds.replace(
                        "\t\tlocal ramp = set.ramp\n",
                        "\t\tlocal levels = Levels :: any\n\t\tlocal rate = levels.ghostRate or levels.ghostSpeed\n\t\tlocal ramp = set.ramp\n",
                        1,
                    )
                ),
            ),
            (
                "M3_keep_ramp_guard",
                lambda: write_speeds_and_resign(
                    base_speeds.replace(
                        "\t\t\tlocal top = levelsOf(Session.GAME_CONFIG)\n",
                        "\t\t\tif (Session.GAME_CONFIG :: any).ramp then\n\t\t\tlocal top = levelsOf(Session.GAME_CONFIG)\n",
                        1,
                    ).replace(
                        "\t\t\tt.expect((pcall(Session.new, classic, 1, under))).toBe(true)\n",
                        "\t\t\tt.expect((pcall(Session.new, classic, 1, under))).toBe(true)\n\t\t\tend\n",
                        1,
                    )
                ),
            ),
            (
                "M4_player_loop_LAST",
                lambda: write_speeds_and_resign(
                    base_speeds.replace(
                        'function()\n\t\t\tfor level = 1, levelsOf(Session.GAME_CONFIG) + 1 do\n\t\t\t\tfor _, frightened in { false, true } do',
                        'function()\n\t\t\tfor level = 1, LAST do\n\t\t\t\tfor _, frightened in { false, true } do',
                        1,
                    )
                ),
            ),
            (
                "M5_narrowed_guard_count_1",
                lambda: write_narrowed(
                    base_narrowed.replace(
                        't.expect(count(src, "if (Session.GAME_CONFIG :: any).ramp then")).toBe(0)',
                        't.expect(count(src, "if (Session.GAME_CONFIG :: any).ramp then")).toBe(1)',
                        1,
                    )
                ),
            ),
            (
                "M6_delete_untouched_assertion_in_speeds",
                lambda: write_speeds_and_resign(
                    base_speeds.replace(
                        "t.expect(gain >= 1.07 and gain <= 1.13).toBe(true)\n",
                        "",
                        1,
                    )
                ),
            ),
            (
                "M7_join_line_onto_comment_in_speeds",
                lambda: write_speeds_and_resign(
                    base_speeds.replace(
                        "-- tenth of a unit on average\n\tlocal function allEqual",
                        "-- tenth of a unit on average local function allEqual",
                        1,
                    )
                ),
            ),
            (
                "M8_delete_count_assertion_in_narrowed",
                lambda: write_narrowed(
                    base_narrowed.replace(
                        't.expect(count(src, "set.tuning, ramp)")).toBe(3)\n',
                        "",
                        1,
                    )
                ),
            ),
        ]

        killed = 0
        for name, mutate in mutants:
            restore()
            mutate()
            ok, out = run_ac(td, all_specs=True)
            if ok:
                print(f"SURVIVED: {name}")
                return 1
            if "FAIL" not in out:
                print(f"NON-ASSERTION ERROR: {name}\n{out}")
                return 1
            killed += 1
            print(f"KILLED: {name}")

        print(f"ALL {killed}/{len(mutants)} MUTANTS KILLED ON ASSERTIONS")
        return 0


if __name__ == "__main__":
    sys.exit(main())
