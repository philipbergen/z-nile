## 2026-12-28, d0149, step

### Decided and why
- Adapted `.trackers/pickman/issues/active/d0149/acceptance/adapters.spec.luau` minimally to landed `f0568` layout via `@tests/lib/moved` (no invariant or `Overrides:` change); recorded as `G1` in `guesses.md` and `D1` in `decisions.md`.
- Implemented `Touch`, `View`, `Camera`, `Controls`, `HudView`, `src/client/init.luau`, `pickman/game-design.md`, and `pickman/architecture.md` matching `d0149.md` and `experiments/prototype.patch` (without the `Awareness` stub).
- Replaced remaining `"swipe"` wording in `pickman/game-design.md` Speed boost bullet so `docs.spec.luau` passes under `D0149_EXACT=1`.
- Fixed 3 strict Luau type errors reported by `zn finish` static preflight: added optional `t: number?` to local `type Event` in `pickman/tests/acceptance/f0110/fold.spec.luau` and cast `{ 1 :: any, "nil" }` in `pickman/tests/place/touch-adapters.spec.luau`.

### Done and left
- Done: all 6 dependencies verified in `done/`; unit/place specs updated and run red-first (`fold.spec.luau` 1/21 red); implementation complete; `stylua --check` and `selene` 0 errors/0 warnings; `luau-lsp analyze` (Roblox + Lune), Rojo builds (`pickman`, `portal`, `games`), skills, hooks, parity, Go fmt/vet/test/build all PASS; `zn check d0149` 8/8 ACs PASS (including `clear.spec.luau` on real `Awareness.ring`, `docs.spec.luau`, `architecture.spec.luau`, `f0126`, `f0143`, `f0158`, `c0155`); `f0013/bench.spec.luau` passed 2/2 when re-run alone (5.16s wall-clock flake under parallel load).
- Left: `zn finish d0149` exits 1 because 3 unrelated watch-selected deploy specs fail inside `tests/run`: `c0015/deploy-cli.spec.luau` (1 fail), `c0015/deploy-e2e.spec.luau` (3 fail), `c0064/deploy.spec.luau` (6 fail). Then `zn trace R0066`, final review (`zz-review --mode final`), and `zn done R0066`.

### Key files
- `pickman/src/shared/Logic/Touch/init.luau`
- `pickman/src/shared/Logic/View/init.luau`
- `pickman/src/client/Camera.luau`
- `pickman/src/client/Controls.luau`
- `pickman/src/client/HudView.luau`
- `pickman/src/client/init.luau`
- `pickman/game-design.md`, `pickman/architecture.md`
- `pickman/tests/unit/Touch/{touch,pick}.spec.luau`, `pickman/tests/unit/View/view.spec.luau`, `pickman/tests/place/touch-adapters.spec.luau`, `pickman/tests/acceptance/f0110/fold.spec.luau`
- `.trackers/pickman/issues/active/d0149/acceptance/adapters.spec.luau` (`G1`/`D1`)

### Tried and failed
- Re-running `zn finish d0149` passed AC1-AC8 and all static/Go checks, and passed 1875/1886 watch specs, but failed `c0015/deploy-cli`, `c0015/deploy-e2e`, and `c0064/deploy` inside `tests/run` (running `portal/scripts/deploy-beta` directly in `pickman/.cache/deploy-cli` outputs `rojo build failed (default.project.json): the project file is missing` on stdout, while inside `tests/run` line 79 sees `false`).
- Note: `sandbox-exec` returns `Operation not permitted` in this session's outer sandbox; `tests/run` refuses partial cache-hit runs with `cannot jail this run`. Also `zn finish` printed a kernel zone warning (`data.kalloc.1024` at 5911058 elements; reboot due).
