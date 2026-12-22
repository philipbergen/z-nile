## 2026-12-21, c0210, step
### Decided and why
- Kept `c0194`'s `./zn tmp new deploy-beta` / `./zn tmp rm` route in `portal/scripts/deploy-beta.luau` as designed ("no script in `portal/scripts` makes or removes a scratch folder but through the checkout's `./zn tmp`").
- Removed `::warning::` prefix from `plan.skipped` lines printed by `portal/scripts/deploy-beta.luau` because `pickman/tests/acceptance/c0064/deploy.spec.luau:180` requires skipped-place output without `::warning::`.
- Stopped and escalated AC3 (`deploy.spec.luau:297`) instead of editing the sequestered acceptance spec, altering `z-nile/go/internal/tmp/tmp.go`, using raw `mktemp`, or deleting `c0194`'s isolation markers from `TMPDIR`.

### Done and left
- Done: Step 0 (`overrides.sh` baseline, E12), Step 1 (renames-only move commit of 8 Luau files from `pickman/scripts` to `portal/scripts`), Step 2 (`.luaurc` aliases), Step 3 (`experience.json`, `experience.luau`), Step 4 (`beta.luau`), Step 5 (`deploy-beta.luau`, `runtime-test.luau`, `cicd.luau`, `portal/tests/runtime/games/structure.luau`), Step 6 (`deploy.yml`), Step 7 (`overrides.patch` applied cleanly), Step 8 (docs).
- Green: `stylua --check` and `selene` (0 errors/warnings) on `portal/scripts` and `portal/tests/runtime/games`; portal suite 651/651 (55 files); `c0210` AC1, AC2, AC4, AC5, AC6, AC7, AC8, AC10, AC11, AC12 PASS; AC9 pickman `c0064/deploy.spec.luau` 7/7 after fix (rest 126/126), z-nile 67/67 (9 files, `ZN_LUAU_SPECS=run`).
- Left: resolve AC3 (`deploy.spec.luau:297` expects empty `TMPDIR`, while `c0194`'s `./zn tmp new` stamps `.git`, `.luaurc`, `.metadata_never_index` via `tmp.Root()`), then re-run `./zn check c0210`, finish `c0210`, build `mutants.md`, run trace + final review (`R0392`).

### Key files
- `.trackers/portal/issues/active/c0210/acceptance/deploy.spec.luau:281-299` (sequestered AC3 scratch check)
- `z-nile/go/internal/tmp/tmp.go:130-198` (`Place()` calls `Root()` when `TMPDIR` is `.../.cache/.tmp`, stamping `.metadata_never_index`, `.git`, `.luaurc`)
- `z-nile/tests/acceptance/c0194/tmp.spec.luau:227` (pins those three markers staying in `.cache/.tmp`)
- `portal/scripts/deploy-beta.luau` (calls `zn tmp new deploy-beta` / `zn tmp rm`)
- `portal/scripts/lib/experience.luau`, `portal/scripts/lib/beta.luau`, `portal/experience.json`

### Tried and failed
- `./zn check c0210`: AC3 failed (`deploy.spec.luau:297: expected "success: ", got "success: .git,.luaurc,.metadata_never_index"`). Confirmed on a bounded build-failure run with a fresh empty `.cache/.tmp` `TMPDIR` that no `deploy-beta.*` folder remains; only the three `c0194` root marker files remain.
- `c0064/deploy.spec.luau:180` failed initially because `deploy-beta.luau` printed `::warning::{line}` for `plan.skipped`; fixed by printing `{line}` directly (re-run 7/7 pass).
- `lune run z-nile/watch-check` does not exist at that path (NotFound).
