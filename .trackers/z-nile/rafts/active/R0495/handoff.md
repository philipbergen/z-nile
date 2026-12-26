## 2026-12-26, c0780, step

### Decided and why
- Synced worktree to `origin/main` (`01fd1946e5`), which already includes both `c0782` (allowing declared `done/*/check.sh` digest overrides) and `c0778` (`R0496`, updating `godview.test.mjs` AC9 `+ Idea` modal and `done/f0630/check.sh` `G=`).
- Deleted stale local branch `R0495/1/c0780` (`32c0746ce4`, from before stop/re-ready; no remote ref existed) and started fresh layer 1 with `./zn start R0495` (draft PR #1654).
- Applied all 5 narrowing edits (`f0630/godview.test.mjs` preserving `c0778`'s AC9 update, `f0703/tributary-tiers.test.mjs` including prior `final-review-001` F2 fix, `f0712/godview-elk.test.mjs`, `c0705/narrowed.spec.luau:76`, and `done/f0630/check.sh` `G=023f4c95c05e74bcbbe6cf9e477821a2d3049676a4c7705ec7bab128ecf9f58b`).
- Adapted synthetic fixtures in `acceptance/godview_narrow_test.go` (`part:()=>innerHTML`, `model.statsScope.key` for `god.stats`, strip unused `money`/`prng` in `noStatsApp`); recorded as `G1` (`--step build`) and `D3`, and refreshed `explainer.html` contract hash (`./zn explain c0780` OK).
- Did NOT bypass `fence.luau` or `preflight c0193-tree` when macOS sandbox nesting refused `sandbox-exec`.

### Done and left
- Done: `c0780` code/spec changes committed (`90fdcb1c8e`), `stylua --check` and `selene` pass on `c0705/narrowed.spec.luau`, `./zn check c0780` passed 4/4 ACs (38s), `GATE PASSED (static)` passed (6.0s), `acceptance/watch.txt` generated.
- Left: run `./zn finish c0780` outside the macOS sandbox (or from a non-sandboxed worker/terminal) so `preflight c0193-tree` can enter `sandbox-exec`, then run final review (`zz-review` final mode, including `Acceptance audit:` for `G1`), confirm harvest, and land with `./zn done R0495`.

### Key files
- `z-nile/tests/acceptance/f0630/godview.test.mjs`
- `z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs`
- `z-nile/tests/acceptance/f0712/godview-elk.test.mjs`
- `z-nile/tests/acceptance/c0705/narrowed.spec.luau`
- `.trackers/z-nile/issues/done/f0630/check.sh`
- `.trackers/z-nile/issues/active/c0780/acceptance/godview_narrow_test.go`
- `.trackers/z-nile/issues/active/c0780/acceptance/watch.txt`
- `.trackers/z-nile/issues/active/c0780/guesses.md` (`G1`)
- `.trackers/z-nile/issues/active/c0780/decisions.md` (`D3`)
- `.trackers/z-nile/issues/active/c0780/explainer.html`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0495/questions.md`

### Tried and failed
- `./zn finish c0780`: 4/4 ACs passed and `GATE PASSED (static)` passed, then `preflight c0193-tree` failed because this agy headless shell is inside a macOS sandbox (`sandbox-exec: sandbox_apply: Operation not permitted`, exit 71) and `fence.luau:1077` refuses unjailed `c0193/tree.spec.luau` when the outer sandbox leaves `.worktree/R0495` and `.git` writable.
- `cd z-nile && lune run tests/run -- tests/acceptance/c0193/tree.spec.luau`: same `cannot jail this run` refusal.
