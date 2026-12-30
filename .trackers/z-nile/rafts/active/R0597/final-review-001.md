# Review 001: R0597 (final mode)
Inputs: f8e0458b5d40 (HEAD), cc4a1d4544d8 (layer commit), `git diff origin/main...HEAD`, `.trackers/z-nile/issues/active/c0857/c0857.md`, `.trackers/z-nile/issues/active/c0857/check.sh`, `.trackers/z-nile/rafts/active/R0597/R0597.md`, `.trackers/z-nile/rafts/active/R0597/check.sh`

## Summary of checks
- **Correctness**: Verified `z-nile/tests/acceptance/f0630/godview.test.mjs` (AC6 `plan.outbox-rulings`, AC8 `plan.sidepane-openers` and `plan.sidepane-triage`, AC9 `idea.attach`), `z-nile/tests/acceptance/f0563/godview-ideas.test.mjs` (AC3), `.trackers/z-nile/issues/done/f0630/check.sh` (`G=` digest updated to `9365db6d428a82963a528fe426420a1a29c5921032aa12d742da2e8b9746c96e`), and `z-nile/tests/tooling/narrowed-godview-mock-pins.spec.luau`. `zn check c0857` passes and bounded `node --test` runs of `f0630/godview.test.mjs` (AC6, AC8, AC9) pass.
- **Sequestration**: `c0857`'s own `check.sh` and `R0597`'s `check.sh` are untouched. `.trackers/z-nile/issues/done/f0630/check.sh` is a promoted `done/` check explicitly named in `c0857.md` under `Overrides:` for its `G=` digest pin update.
- **Weak tests**: `narrowed-godview-mock-pins.spec.luau` checks all four narrowed slot assertions in `f0630/godview.test.mjs`, the removed `idea.attach` script pin in `f0563/godview-ideas.test.mjs`, and recomputes the ID-masked SHA-256 digest against `f0630/check.sh`.
- **Design adherence & unreviewed easy design**: `c0857` is an `easy` chore with a `### Short note`. The diff matches the note's Problem, Change, Files, Test, and Risk accurately with zero runtime or `zn` changes; no level raise is needed.
- **Architecture rules, Performance, Repository safety, Bounded commands**: Test-only chore; no runtime code, no unbounded commands, and `narrowed-godview-mock-pins.spec.luau` is strictly read-only.
- **Overrides & Regressions**: All three overridden files (`z-nile/tests/acceptance/f0630/godview.test.mjs`, `z-nile/tests/acceptance/f0563/godview-ideas.test.mjs`, `.trackers/z-nile/issues/done/f0630/check.sh`) are explicitly listed on `c0857.md`'s `Overrides:` line.
- **Mutants, Lessons, Avoid list, Taste**: `risk: easy` (no `mutants.md` required); no lessons repeated; no Avoid list or `taste.md` violations.

## Judged criteria (final mode)
none

Verdict: approve
