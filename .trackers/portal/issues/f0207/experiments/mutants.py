#!/usr/bin/env python3
"""Prototype, promote-check, compatibility, and 17-mutant check for f0207 (Free game timer).

Clones the worktree with --no-hardlinks into a temp dir, applies prototype.patch,
runs `./zn promote-check f0207`, runs all 3 f0207 acceptance specs plus all promoted
f0205 and f0208 acceptance specs, then runs 17 targeted mutants (one per row in
Rules and mutants) and verifies every mutant fails on an assertion.
"""
import glob
import os
import shutil
import subprocess
import sys
import tempfile

WT = os.path.abspath(os.path.join(os.path.dirname(__file__), "../../../../.."))
PATCH = os.path.join(os.path.dirname(__file__), "prototype.patch")


def run_specs(portal: str, specs: list[str]) -> tuple[bool, str]:
    p = subprocess.run(
        ["lune", "run", "tests/run", "--", *specs],
        cwd=portal,
        capture_output=True,
        text=True,
    )
    return p.returncode == 0, p.stdout + p.stderr


def main() -> int:
    with tempfile.TemporaryDirectory(prefix="f0207-mutants-") as td:
        subprocess.run(
            ["git", "clone", "--no-hardlinks", WT, td],
            check=True,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        # Copy uncommitted prep files from WT
        for rel in [
            "portal/.tracker/architecture.md",
            "portal/.tracker/issues/f0207/f0207.md",
            "portal/.tracker/issues/f0207/check.sh",
        ]:
            shutil.copy2(os.path.join(WT, rel), os.path.join(td, rel))
        acc_src = os.path.join(WT, "portal/.tracker/issues/f0207/acceptance")
        acc_dst = os.path.join(td, "portal/.tracker/issues/f0207/acceptance")
        if os.path.exists(acc_dst):
            shutil.rmtree(acc_dst)
        shutil.copytree(acc_src, acc_dst)

        subprocess.run(["git", "apply", PATCH], cwd=td, check=True)
        portal = os.path.join(td, "portal")

        # 1. promote-check
        pc = subprocess.run(
            ["../zn", "promote-check", "f0207"],
            cwd=portal,
            capture_output=True,
            text=True,
        )
        if pc.returncode != 0:
            print("PROMOTE-CHECK FAILED:\n" + pc.stdout + pc.stderr)
            return 1
        print("PROMOTE-CHECK: OK")

        # 2. Baseline: f0207 + f0205 + f0208
        f0207_specs = [
            ".tracker/issues/f0207/acceptance/timer.spec.luau",
            ".tracker/issues/f0207/acceptance/server.spec.luau",
            ".tracker/issues/f0207/acceptance/client.spec.luau",
        ]
        compat_specs = sorted(
            os.path.relpath(p, portal)
            for p in glob.glob(os.path.join(portal, "tests/acceptance/f0205/*.spec.luau"))
            + glob.glob(os.path.join(portal, "tests/acceptance/f0208/*.spec.luau"))
        )
        ok, out = run_specs(portal, f0207_specs + compat_specs)
        if not ok:
            print("BASELINE FAILED:\n" + out)
            return 1
        print(f"BASELINE: PASS ({len(f0207_specs)} f0207 + {len(compat_specs)} f0205/f0208 specs)")

        card_p = os.path.join(portal, "src/shared/Logic/Card/init.luau")
        cards_p = os.path.join(portal, "src/server/Cards.luau")
        view_p = os.path.join(portal, "src/client/CarouselView.luau")
        with open(card_p) as f:
            base_card = f.read()
        with open(cards_p) as f:
            base_cards = f.read()
        with open(view_p) as f:
            base_view = f.read()

        def restore() -> None:
            with open(card_p, "w") as f:
                f.write(base_card)
            with open(cards_p, "w") as f:
                f.write(base_cards)
            with open(view_p, "w") as f:
                f.write(base_view)

        def sub(path: str, base: str, old: str, new: str) -> None:
            assert old in base, f"pattern not found in {path}: {old!r}"
            mut = base.replace(old, new, 1)
            assert mut != base
            with open(path, "w") as f:
                f.write(mut)

        timer_s = [".tracker/issues/f0207/acceptance/timer.spec.luau"]
        server_s = [".tracker/issues/f0207/acceptance/server.spec.luau"]
        client_s = [".tracker/issues/f0207/acceptance/client.spec.luau"]

        mutants = [
            ("M01_countdown_floor", timer_s, lambda: sub(card_p, base_card, "local total = math.ceil(seconds)", "local total = math.floor(seconds)")),
            ("M02_countdown_no_clamp", timer_s, lambda: sub(card_p, base_card, "if not finite(seconds) or seconds <= 0 then", "if not finite(seconds) then")),
            ("M03_remaining_clock_back_zero", timer_s, lambda: sub(card_p, base_card, "if not finite(receivedAt) or not finite(now) or now < receivedAt then\n\t\treturn math.ceil(wait)", "if not finite(receivedAt) or not finite(now) or now < receivedAt then\n\t\treturn 0")),
            ("M04_at_no_flip_at_zero", timer_s, lambda: sub(card_p, base_card, "if left == 0 then\n\t\treturn { published = true, free = true, wait = nil }", "if left == 0 then\n\t\treturn { published = true, free = false, wait = 0 }")),
            ("M05_due_no_flip_at_zero", timer_s, lambda: sub(card_p, base_card, "if left <= 0 then\n\t\t\treturn true, nil", "if left <= 0 then\n\t\t\treturn false, 0")),
            ("M06_badge_timer_when_free", timer_s, lambda: sub(card_p, base_card, 'return { kind = "free", struck = "", text = words.free, timer = "" }', 'return { kind = "free", struck = "", text = words.free, timer = "00:01" }')),
            ("M07_badge_no_fallback_prefix", timer_s, lambda: sub(card_p, base_card, "local prefix = words.nextFree or DEFAULT_NEXT_FREE", 'local prefix = words.nextFree or ""')),
            ("M08_states_leak_wait_when_free", timer_s, lambda: sub(card_p, base_card, "local w = if p and f == false and positiveWhole(waits[e.name]) then waits[e.name] else nil", "local w = if p and positiveWhole(waits[e.name]) then waits[e.name] else nil")),
            ("M09_parse_accept_zero_wait", timer_s, lambda: sub(card_p, base_card, "return finite(n) and n > 0 and n == math.floor(n)", "return finite(n) and n >= 0 and n == math.floor(n)")),
            ("M10_answer_drop_nextFree_on_busy", timer_s, lambda: sub(card_p, base_card, "return { free = was.free, nextFree = was.nextFree, busy = 1, down = was.down }, waits.busy", "return { free = was.free, nextFree = nil, busy = 1, down = was.down }, waits.busy")),
            ("M11_badge_split_too_small", timer_s, lambda: sub(card_p, base_card, "Card.BADGE_SPLIT = 0.5", "Card.BADGE_SPLIT = 0.2")),
            ("M12_server_sends_raw_nextFree", server_s, lambda: sub(cards_p, base_cards, "local isFree, left = Card.due(r, now)", "local isFree, left = r.free, r.nextFree")),
            ("M13_server_no_flip_at_nextFree", server_s, lambda: sub(cards_p, base_cards, "local isFree, left = Card.due(r, now)", "local isFree, left = Card.due(r, 0)")),
            ("M14_client_no_split_height", client_s, lambda: sub(view_p, base_view, "local rowH = if hasTimer then Card.BADGE_SPLIT else 1", "local rowH = 1")),
            ("M15_client_no_render_tick", client_s, lambda: sub(view_p, base_view, "if left ~= lastShown[entry.name] then", "if false and left ~= lastShown[entry.name] then")),
            ("M16_client_no_reask_on_expiry", client_s, lambda: sub(view_p, base_view, "if needAsk and cardsRemote ~= nil then", "if false and needAsk and cardsRemote ~= nil then")),
            ("M17_draw_ignores_drawBadge", client_s, lambda: sub(view_p, base_view, "\t\tdrawBadge(entry.name, now)", "\t\tdrawBadge(entry.name, receivedAt)")),
        ]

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
