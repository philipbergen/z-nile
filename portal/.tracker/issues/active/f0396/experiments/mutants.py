#!/usr/bin/env python3
"""Prototype, promote-check, compatibility, and 14-mutant check for f0396 (Portal start level picker).

Clones the worktree with --no-hardlinks into a temp dir, applies prototype.patch,
adds a minimal StartLevel unit spec for architecture.spec, runs `./zn promote-check f0396`,
runs all 4 f0396 acceptance specs plus all promoted f0205, f0206, and f0208 acceptance specs,
then runs 14 targeted mutants and verifies every mutant fails on an assertion.
"""
import glob
import os
import shutil
import subprocess
import sys
import tempfile

WT = os.path.abspath(os.path.join(os.path.dirname(__file__), "../../../../.."))
PATCH = os.path.join(os.path.dirname(__file__), "prototype.patch")

UNIT_SPEC = """--!strict
local StartLevel = require("@logic/StartLevel")
local t = require("@tests/lib/t")

return t.spec("StartLevel", function(it)
\tit("decodes and chooses valid levels", function()
\t\tt.expect(StartLevel.choose(StartLevel.decode({ best = 4 }), 3)).toEqual({ best = 4, next = 3 })
\tend)
end)
"""


def run_specs(portal: str, specs: list[str]) -> tuple[bool, str]:
    p = subprocess.run(
        ["lune", "run", "tests/run", "--", *specs],
        cwd=portal,
        capture_output=True,
        text=True,
    )
    return p.returncode == 0, p.stdout + p.stderr


def main() -> int:
    with tempfile.TemporaryDirectory(prefix="f0396-mutants-") as td:
        subprocess.run(
            ["git", "clone", "--no-hardlinks", WT, td],
            check=True,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        for rel in [
            "portal/.tracker/architecture.md",
            "portal/.tracker/issues/f0396/f0396.md",
            "portal/.tracker/issues/f0396/check.sh",
        ]:
            shutil.copy2(os.path.join(WT, rel), os.path.join(td, rel))
        acc_src = os.path.join(WT, "portal/.tracker/issues/f0396/acceptance")
        acc_dst = os.path.join(td, "portal/.tracker/issues/f0396/acceptance")
        if os.path.exists(acc_dst):
            shutil.rmtree(acc_dst)
        shutil.copytree(acc_src, acc_dst)

        subprocess.run(["git", "apply", PATCH], cwd=td, check=True)
        portal = os.path.join(td, "portal")

        unit_dir = os.path.join(portal, "tests/unit/StartLevel")
        os.makedirs(unit_dir, exist_ok=True)
        with open(os.path.join(unit_dir, "start-level.spec.luau"), "w") as f:
            f.write(UNIT_SPEC)

        # 1. promote-check
        pc = subprocess.run(
            ["../zn", "promote-check", "f0396"],
            cwd=portal,
            capture_output=True,
            text=True,
        )
        if pc.returncode != 0:
            print("PROMOTE-CHECK FAILED:\n" + pc.stdout + pc.stderr)
            return 1
        print("PROMOTE-CHECK: OK")

        # 2. Baseline: f0396 + f0205 + f0206 + f0208
        f0396_specs = [
            ".tracker/issues/f0396/acceptance/start-level.spec.luau",
            ".tracker/issues/f0396/acceptance/server.spec.luau",
            ".tracker/issues/f0396/acceptance/client.spec.luau",
            ".tracker/issues/f0396/acceptance/place.spec.luau",
        ]
        compat_specs = sorted(
            os.path.relpath(p, portal)
            for p in glob.glob(os.path.join(portal, "tests/acceptance/f0205/*.spec.luau"))
            + glob.glob(os.path.join(portal, "tests/acceptance/f0206/*.spec.luau"))
            + glob.glob(os.path.join(portal, "tests/acceptance/f0208/*.spec.luau"))
        )
        ok, out = run_specs(portal, f0396_specs + compat_specs)
        if not ok:
            print("BASELINE FAILED:\n" + out)
            return 1
        print(f"BASELINE: PASS ({len(f0396_specs)} f0396 + {len(compat_specs)} f0205/f0206/f0208 specs)")

        paths = {
            "sl": os.path.join(portal, "src/shared/Logic/StartLevel/init.luau"),
            "pb": os.path.join(portal, "src/server/PickmanBests.luau"),
            "plays": os.path.join(portal, "src/server/Plays.luau"),
            "lp": os.path.join(portal, "src/client/LevelPicker.luau"),
            "btns": os.path.join(portal, "src/client/PlayButtons.luau"),
            "ms": os.path.join(portal, "src/server/Main.server.luau"),
            "mc": os.path.join(portal, "src/client/Main.client.luau"),
        }
        bases = {k: open(p).read() for k, p in paths.items()}

        def restore() -> None:
            for k, p in paths.items():
                with open(p, "w") as f:
                    f.write(bases[k])

        def sub(key: str, old: str, new: str) -> None:
            base = bases[key]
            assert old in base, f"pattern not found in {key}: {old!r}"
            mut = base.replace(old, new, 1)
            assert mut != base
            with open(paths[key], "w") as f:
                f.write(mut)

        sl_s = [".tracker/issues/f0396/acceptance/start-level.spec.luau"]
        srv_s = [".tracker/issues/f0396/acceptance/server.spec.luau"]
        cli_s = [".tracker/issues/f0396/acceptance/client.spec.luau"]
        plc_s = [".tracker/issues/f0396/acceptance/place.spec.luau"]

        mutants = [
            ("M01_wrong_store_name", sl_s, lambda: sub("sl", 'StartLevel.STORE = "PickmanBest"', 'StartLevel.STORE = "PortalBest"')),
            ("M02_decode_accepts_zero", sl_s, lambda: sub("sl", "n >= 1", "n >= 0")),
            ("M03_choose_clamps_to_best", sl_s, lambda: sub("sl", "StartLevel.valid(requested, r.best) or 1", "StartLevel.valid(requested, r.best) or r.best")),
            ("M04_picker_shown_at_1", sl_s, lambda: sub("sl", "shown = b >= 2,", "shown = b >= 1,")),
            ("M05_step_raw_delta", sl_s, lambda: sub("sl", "return math.clamp(p.level + d, 1, b)", "return math.clamp(p.level + delta, 1, b)")),
            ("M06_priority_3000", sl_s, lambda: sub("sl", "StartLevel.PRIORITY = 2500", "StartLevel.PRIORITY = 3000")),
            ("M07_wide_arrows_tiny_text", sl_s, lambda: sub("sl", "StartLevel.ARROW_WIDTH = 0.18", "StartLevel.ARROW_WIDTH = 0.40")),
            ("M08_bests_skips_decode", srv_s, lambda: sub("pb", "player:SetAttribute(StartLevel.ATTRIBUTE, StartLevel.decode(raw).best)", "player:SetAttribute(StartLevel.ATTRIBUTE, 99)")),
            ("M09_choose_writes_raw_requested", srv_s, lambda: sub("pb", "return StartLevel.choose(StartLevel.decode(raw), requested)", "return { best = StartLevel.decode(raw).best, next = requested }")),
            ("M10_plays_skips_choose_on_pickman", srv_s, lambda: sub("plays", "PickmanBests.choose(player, slot.level)", "-- skipped")),
            ("M11_picker_steps_when_not_focused", cli_s, lambda: sub("lp", "or CarouselView.focused() ~= StartLevel.TITLE", "")),
            ("M12_buttons_sends_3_args_always", cli_s, lambda: sub("btns", 'remote:FireServer("play", name, kind, level)', 'remote:FireServer("play", name, kind)')),
            ("M13_require_without_start", plc_s, lambda: sub("ms", 'require("./PickmanBests").start()', 'local _ = require("./PickmanBests")')),
            ("M14_levelpicker_before_carousel", plc_s, lambda: sub("mc", 'require("./CarouselView").start()', 'require("./LevelPicker").start()\nrequire("./CarouselView").start()') or sub("mc", '\nrequire("./LevelPicker").start()\n', "\n")),
        ]

        # Fix M14 cleanly as a single replacement function
        def m14() -> None:
            base = bases["mc"]
            mut = base.replace('\nrequire("./LevelPicker").start()', "")
            mut = mut.replace(
                'require("./CarouselView").start()',
                'require("./LevelPicker").start()\nrequire("./CarouselView").start()',
                1,
            )
            assert mut != base
            with open(paths["mc"], "w") as f:
                f.write(mut)

        mutants[-1] = ("M14_levelpicker_before_carousel", plc_s, m14)

        killed = 0
        for name, specs, mutate in mutants:
            restore()
            mutate()
            ok, out = run_specs(portal, specs)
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
