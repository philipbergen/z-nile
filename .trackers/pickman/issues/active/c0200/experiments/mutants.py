#!/usr/bin/env python3
"""Prototype, promote-check, and 10-mutant check for c0200 (Switch to arcade travel)."""
import os
import shutil
import subprocess
import sys
import tempfile

WT = os.path.abspath(os.path.join(os.path.dirname(__file__), "../../../../.."))
PATCH = os.path.join(os.path.dirname(__file__), "prototype.patch")


def run_specs(pk: str, specs: list[str]) -> tuple[bool, str]:
    p = subprocess.run(
        ["lune", "run", "tests/run", "--", *specs],
        cwd=pk,
        capture_output=True,
        text=True,
    )
    return p.returncode == 0, p.stdout + p.stderr


def main() -> int:
    with tempfile.TemporaryDirectory(prefix="c0200-mutants-") as td:
        subprocess.run(
            ["git", "clone", "--no-hardlinks", WT, td],
            check=True,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        # Copy uncommitted prep files from WT
        for rel in [
            ".trackers/pickman/issues/c0200/c0200.md",
            ".trackers/pickman/issues/c0200/check.sh",
            ".trackers/pickman/issues/c0200/acceptance/place.spec.luau",
            ".trackers/pickman/issues/c0200/acceptance/narrowed.spec.luau",
        ]:
            shutil.copy2(os.path.join(WT, rel), os.path.join(td, rel))

        subprocess.run(["git", "apply", PATCH], cwd=td, check=True)
        pk = os.path.join(td, "pickman")

        # 1. promote-check
        pc = subprocess.run(
            ["../zn", "promote-check", "c0200"],
            cwd=pk,
            capture_output=True,
            text=True,
        )
        if pc.returncode != 0:
            print("PROMOTE-CHECK FAILED:\n" + pc.stdout + pc.stderr)
            return 1
        print("PROMOTE-CHECK: OK")

        # 2. Baseline: AC1-AC5
        ac_specs = [
            "../.trackers/pickman/issues/c0200/acceptance/place.spec.luau",
            "../.trackers/pickman/issues/c0200/acceptance/logic.spec.luau",
            "../.trackers/pickman/issues/c0200/acceptance/adapters.spec.luau",
            "../.trackers/pickman/issues/c0200/acceptance/narrowed.spec.luau",
            "tests/acceptance/f0061/travel.spec.luau",
            "tests/acceptance/f0061/lobby-run.spec.luau",
            "tests/acceptance/f0061/lobby-place.spec.luau",
            "tests/acceptance/f0065/place.spec.luau",
            "tests/acceptance/f0026/adapters.spec.luau",
            "tests/acceptance/d0124/adapters.spec.luau",
            "tests/acceptance/c0128/golden.spec.luau",
            "tests/acceptance/c0128/titles.spec.luau",
            "tests/acceptance/c0128/guards.spec.luau",
            "tests/acceptance/c0380/narrowed.spec.luau",
            "tests/acceptance/f0126/views.spec.luau",
            "tests/acceptance/f0148/lobby.spec.luau",
            "tests/acceptance/c0202/arrival.spec.luau",
            "tests/acceptance/c0202/offer.spec.luau",
            "tests/acceptance/c0202/lobby.spec.luau",
            "tests/acceptance/c0202/records.spec.luau",
            "tests/acceptance/c0202/status.spec.luau",
            "tests/unit/Lobby/layout.spec.luau",
            "tests/place/decline-during-revive.spec.luau",
            "tests/meta/architecture.spec.luau",
        ]
        ok, out = run_specs(pk, ac_specs)
        if not ok:
            print("BASELINE FAILED:\n" + out)
            return 1
        print(f"BASELINE: PASS ({len(ac_specs)} specs)")

        files = {
            "starts": os.path.join(pk, "src/lobby/server/Starts.luau"),
            "lobby": os.path.join(pk, "src/shared/Logic/Lobby/init.luau"),
            "arch": os.path.join(pk, "architecture.md"),
            "fe": os.path.join(pk, "tests/lib/fakeengine.luau"),
            "travel_spec": os.path.join(pk, "tests/acceptance/f0061/travel.spec.luau"),
            "golden": os.path.join(pk, "tests/acceptance/c0128/golden.spec.luau"),
        }
        bases = {k: open(p).read() for k, p in files.items()}
        travel_dir = os.path.join(pk, "src/shared/Logic/Travel")

        def restore() -> None:
            if os.path.exists(travel_dir):
                shutil.rmtree(travel_dir)
            for k, p in files.items():
                with open(p, "w") as f:
                    f.write(bases[k])

        def sub(key: str, old: str, new: str) -> None:
            base = bases[key]
            assert old in base, f"pattern not found in {key}: {old!r}"
            mut = base.replace(old, new, 1)
            assert mut != base
            with open(files[key], "w") as f:
                f.write(mut)

        place_s = ["../.trackers/pickman/issues/c0200/acceptance/place.spec.luau"]
        logic_s = ["../.trackers/pickman/issues/c0200/acceptance/logic.spec.luau"]
        adap_s = ["../.trackers/pickman/issues/c0200/acceptance/adapters.spec.luau"]
        narr_s = ["../.trackers/pickman/issues/c0200/acceptance/narrowed.spec.luau"]

        def m1_keep_travel() -> None:
            os.makedirs(travel_dir, exist_ok=True)
            with open(os.path.join(travel_dir, "init.luau"), "w") as f:
                f.write("--!strict\nreturn {}\n")

        mutants = [
            ("M01_keep_pickman_travel", place_s, m1_keep_travel),
            ("M02_starts_uses_shared_travel", place_s, lambda: sub("starts", "@game/ReplicatedStorage/Arcade/Logic/Travel", "@game/ReplicatedStorage/Shared/Logic/Travel")),
            ("M03_arch_keeps_lobby_travel_dep", place_s, lambda: sub("arch", "Movement -> Maze\n", "Lobby -> Travel\nMovement -> Maze\n")),
            ("M04_lobby_wrong_cooling_phase", logic_s, lambda: sub("lobby", 'status == "cooling"', 'status == "cool"')),
            ("M05_fakeengine_keeps_travel_in_LOGIC", adap_s, lambda: sub("fe", "local LOGIC: { [string]: any } = {", "local LOGIC: { [string]: any } = {\n\tTravel = Travel,")),
            ("M06_starts_drops_destination_check", adap_s, lambda: sub("starts", "Travel.destination(", "((function(_: any) return nil end))(")),
            ("M07_narrowed_delete_assertion_in_travel_spec", narr_s, lambda: sub("travel_spec", '\t\tt.expect(Travel.status(tr, "a", 1)).toBe("idle")\n', "")),
            ("M08_narrowed_stale_D26_in_golden", narr_s, lambda: sub("golden", "74cf2df8cb0b8ff0c468090186df3ea97447a1be72c1074756d8cfbe5a23651f", "edfd74c3cd76d3eccd827af745ee6e671262c6f607232fef5a02713b4ef63074")),
        ]

        killed = 0
        for name, specs, mutate in mutants:
            restore()
            mutate()
            ok, out = run_specs(pk, specs)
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
