## 2026-12-27, c0829, stop

### Decided and why
- Applied the exact 3-file change from `c0829.md` (`deploy.yml`, `SETUP.md`, `z-nile/tests/acceptance/c0172/deploy.spec.luau`) after confirming baseline `AC1` (`push on main: false`) and `AC2` (`start the workflow and skip the job` present) failed for expected assertion reasons.
- Skipped `mutants.md` because `z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- Stopped without touching `.trackers/z-nile/issues/f0428/guesses.md` because `zn audit` fails on `origin/main` (red `main`), outside `R0575`'s scope.

### Done and left
- Done: `R0575/1/c0829` started (draft PR #1740); 3 edits committed; `stylua --check` clean; `AC1` PASS, `AC2` PASS; 11 of 12 `AC3` specs PASS (`c0210/workflow`, `f0209/docs`, `c0015/docs`, `c0015/workflow`, `c0064/workflow`, `c0172/deploy`, `c0120/ci`, `c0048/board-workflow`, `c0001/ci-workflow`, `c0172/narrowed`, `c0549/registry`).
- Left: once `main` is green (`ERROR moved-guess` in `.trackers/z-nile/issues/f0428/guesses.md:13` fixed), sync/restack if needed, re-run `zn check c0829` (confirm `c0489/layout-and-treehash.spec.luau` passes), append Verification log, `zn finish c0829`, `zn trace R0575`, final adversarial review, harvest check, and `zn done R0575`.

### Key files
- `.github/workflows/deploy.yml`
- `SETUP.md`
- `z-nile/tests/acceptance/c0172/deploy.spec.luau`
- `.trackers/z-nile/issues/f0428/guesses.md` (pre-existing red `main` failure on line 13)

### Tried and failed
- `zn check c0829` failed only on `AC3` -> `z-nile/tests/acceptance/c0489/layout-and-treehash.spec.luau:206` (`zn audit` exited 1 due to `ERROR moved-guess .trackers/z-nile/issues/f0428: f0428: guesses.md does not parse: line 13 is not a guess: ""`, present on `origin/main` from `686f4ac28b`).
