## 2026-12-26, c0807, step

### Decided and why
- Applied the exact self-contained `swapAgyBlock` from `c0807.md` to all three promoted specs (`c0494/lineup-invariants.spec.luau`, `c0500/promoted-specs.spec.luau`, `c0500/tooling-specs.spec.luau`).
- Stopped with `questions.md` (`Q1`) instead of modifying `c0500/tooling-specs.spec.luau`'s `withXhigh` expectation at line 318: `c0807.md`'s Non-goals explicitly forbid editing any `xhigh` assertion, while `z-nile/check.sh --affected` always runs modified Luau specs even when `luau_specs = "suspended"`.
- Committed the three `swapAgyBlock` edits on `R0539/1/c0807` so the next worker can resume cleanly once `Q1` is answered.

### Done and left
- Done: `./zn start R0539` (draft PR #1686); `./zn focus c0807`; updated `swapAgyBlock` in all 3 target specs; `stylua --check` PASS; `selene --quiet` PASS (0 errors, 0 warnings); `./zn check c0807` PASS (3/3: AC1, AC2, AC3); `c0494/lineup-invariants.spec.luau` (2/2) and `c0500/promoted-specs.spec.luau` (2/2) PASS in `z-nile/check.sh --affected`.
- Left: resolve `Q1` (pre-existing `withXhigh` failure at `c0500/tooling-specs.spec.luau:318`), pass `z-nile/check.sh --affected`, record `decisions.md`, `./zn finish c0807`, trace skeleton, final review, harvest, and `Ready to merge`.

### Key files
- `z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau` (`swapAgyBlock` at line 673)
- `z-nile/tests/acceptance/c0500/promoted-specs.spec.luau` (`swapAgyBlock` at line 135)
- `z-nile/tests/acceptance/c0500/tooling-specs.spec.luau` (`swapAgyBlock` at line 154; failing `withXhigh` assertion at line 318)
- `.trackers/z-nile/issues/active/c0807/c0807.md` (Non-goals and E2/D2 notes)

### Tried and failed
- `z-nile/check.sh --affected` exited 1: `FAIL tests/acceptance/c0500/tooling-specs.spec.luau :: AC2: tooling specs still fail when their structural invariants are violated` — `expected "xhigh:tests/tooling/models-pin.spec.luau:false", got "xhigh:tests/tooling/models-pin.spec.luau:true"` (line 318). `luau_specs = "suspended"` only skips unchanged specs (`c0049/spec-isolation.spec.luau`), not modified ones.

## 2026-12-26, Q1 resolution (Option 1 — drifted pre-f0661 expectation)
- Proceed with **Option 1**: align the stale pre-`f0661` `withXhigh` expectation in `z-nile/tests/acceptance/c0500/tooling-specs.spec.luau` (line 318) with `main`'s already-landed `f0661` contract (matching `c0500/promoted-specs.spec.luau`): `true` for `models-pin`, `models-review-table`, and `models-activities`, and `false` for `model-cmd`.
- This is a mechanical drifted-spec alignment to `main`'s landed `f0661` contract (not weakening an active invariant; `c0807` already declares `z-nile/tests/acceptance/c0500/tooling-specs.spec.luau` in `Overrides:`). Record this cleanly in `decisions.md`, verify `./zn check c0807` (3/3 PASS) and `z-nile/check.sh --affected` PASS, run `./zn finish c0807`, `R0539/check.sh`, trace, final review, and stage with `./zn done R0539 --stage`.
