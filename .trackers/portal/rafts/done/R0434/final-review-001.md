# Review 001: R0434 (final mode)
Inputs: `origin/main` (fc478ecf2 after `./zn sync --fetch`)...`HEAD` (`631dd9d6de`, branch `R0434/1/c0392`); `.trackers/portal/rafts/active/R0434/R0434.md`, `check.sh`, `spend.md`; `.trackers/portal/issues/active/c0392/c0392.md`, `check.sh`, `acceptance/narrow.py`, `approval.md`, `design-review-001.md`, `design-refute-001.md`, `harvest.md`, `results.txt`; `.trackers/portal/issues/done/c0210/check.sh` (blob `64800845a5ae99cbacec6c536fe08b863dec3365`); `./zn capture c0392` (`4259b03c8`); `portal/game-design.md`; `portal/architecture.md`; `taste.md`; `origin/main:z-nile/settings.toml`; `git diff origin/main...HEAD`.

## Code checks summary
- **Correctness**: PASS. `631dd9d6de` deletes `portal/tests/acceptance/c0210/lobby-start.spec.luau` (blob `fbc4a44437`, 163 lines) and nothing else outside `.trackers/` bookkeeping. `.trackers/portal/issues/done/c0210/check.sh` is already blob `64800845a5ae99cbacec6c536fe08b863dec3365` (pre-ready tracker PR landed on `main`). `z-nile/check.sh --affected` passed (`GATE PASSED (affected)`). `./zn check c0392` passed (`proof-cache: hit item-check c0392 (e9612c360b1e)`). Direct execution of `bash .trackers/portal/issues/active/c0392/check.sh` passed AC1 (`narrow.py`) and 10/11 of AC2's `c0210/check.sh` (all portal checks AC1–AC8, AC10, AC12 and all 20 pickman specs in AC9, 134 passed / 0 failed); only the `z-nile` subshell inside `c0210`'s AC9 refused to nest `sandbox-exec` under this reviewer session's outer macOS Seatbelt sandbox.
- **Sequestration**: PASS. `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` is empty.
- **Weak tests**: PASS. No new tests added in the diff; `acceptance/narrow.py` deterministically verifies exact git blob SHA-1s for all 11 kept files in `portal/tests/acceptance/c0210/` and `done/c0210/check.sh`, absence of `lobby-start.spec.luau` and `done/c0210/acceptance`, and `git grep --untracked` for `lobby-start` and `lobby-start.spec.luau`.
- **Design adherence**: PASS. Matches `c0392.md` Design and the owner's `Scope decision (user, 2026-11-16): "a"` / `Ruled (user, 2026-11-16)` exactly.
- **Architecture rules**: PASS. No `portal/src/` code touched; no dependency or authority changes.
- **Performance**: PASS. No runtime code touched; `narrow.py` runs in under a second.
- **Repository safety**: PASS. No spec, `check.sh`, script, or guard modified or weakened in the diff; `narrow.py` is read-only.
- **Everything in the first round**: PASS. Full diff inspected.
- **Lessons**: PASS. Checked `./zn lessons final-review` and `./zn lessons narrow`; no lesson violated.
- **Ruling line in the diff**: PASS. Diff adds no `shipped:` or `Ruled (user, …)` line.
- **Bounded commands**: PASS. No scripts or unbounded commands added in the diff.
- **Regressions and the Overrides check**: PASS. The sole promoted acceptance spec removed (`portal/tests/acceptance/c0210/lobby-start.spec.luau`) is declared on `c0392.md:155` (`Overrides:`).
- **Mutants**: PASS. `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`, and the layer touches only `*.spec.luau` and `.trackers/` bookkeeping; `c0392.md` carries its E7-verified `Rules and mutants` table.
- **Comprehension goldfish**: PASS. Single commit matches Design and owner-ruled scope end to end.
- **Evidence verification**: PASS. `narrow.py`, `z-nile/check.sh --affected`, `done/c0210/check.sh` blob `64800845`, and `git diff origin/main...HEAD` directly verified.
- **Code simplification**: PASS. Minimal 1-file deletion.
- **Avoid list**: PASS. No entry in `portal/game-design.md` or `c0392.md` violated.
- **Taste**: PASS. No line of `taste.md` violated.
- **Design review / Level**: `c0392` has `design-review-001.md` (with `design-refute-001.md`, user ruling on F1, and owner approval on `2026-12-23` after the `2026-12-22` re-prep onto bound `R0392`). Re-prep design checked against Design mode's checks (Producer/Consumer/Lifecycle Matrix, E7 on both builds, blob pins): clean. No `Level:` raise needed.

No findings.

## Judged criteria (final mode)
- None (c0392.md:185-186 declares `### Judged` as `None.`).

Verdict: approve
