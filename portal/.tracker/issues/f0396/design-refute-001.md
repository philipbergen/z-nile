# Design Refute 001 — f0396

### F1 [high] — Prototype, `promote-check`, `f0205`/`f0206`/`f0208` compatibility, and 14/14 mutation check
- **Disposition**: accept
- **Changes made**:
  1. Built `portal/.tracker/issues/f0396/experiments/prototype.patch` implementing `StartLevel/init.luau`, `PickmanBests.luau`, `Plays.luau`, `Main.server.luau`, `LevelPicker.luau`, `PlayButtons.luau`, `Main.client.luau`, and `portal/tests/inputs.tsv` (`stylua --check` and `selene` clean).
  2. Added and ran `portal/.tracker/issues/f0396/experiments/mutants.py` via `./zn run --time 240` in a `--no-hardlinks` temp clone:
     - Verified `./zn promote-check f0396` passes with strict type-checking against the prototype's real `StartLevel`, `PickmanBests`, and `LevelPicker` modules.
     - Verified all 4 `f0396` acceptance specs (`start-level`, `server`, `client`, `place`) AND all promoted `f0205`, `f0206`, and `f0208` acceptance specs pass on the prototype, proving `Overrides: none`.
     - Verified all 14 mutants (all 13 original rows plus `M14_levelpicker_before_carousel` for F2 boot ordering and `M13_require_without_start` for F2 non-vacuous `.start()` check) are killed on assertions (`14/14`).
  3. Recorded the prototype, `promote-check`, and mutation results in `## Unknowns & experiments` and updated every row in `### Rules and mutants` to `run`.

### F2 [high] — Replace vacuous `boots` helper in `acceptance/place.spec.luau` with runtime spy + boot-order check
- **Disposition**: accept
- **Changes made**:
  1. Replaced `code` and `boots` in `portal/.tracker/issues/f0396/acceptance/place.spec.luau` with `starts(main, target)` and `bootOrder(main, watched)` spy runners (matching `portal/tests/acceptance/f0206/place.spec.luau:57-102,161-184`).
  2. Verified `Main.server` calls `PickmanBests.start()` once and `Main.client` calls `LevelPicker.start()` once after both `CarouselView.start()` and `PlayButtons.start()`.
  3. Proven by `M13_require_without_start` (requiring `./PickmanBests` without calling `.start()`) and `M14_levelpicker_before_carousel` (booting `LevelPicker` before `CarouselView`), both killed on assertions in `experiments/mutants.py`.
