# Review 002: f0396 (design mode)
Inputs: 3462ae17a (portal/.tracker/issues/f0396/design-review-001.md, portal/.tracker/issues/f0396/design-refute-001.md, portal/.tracker/issues/f0396/f0396.md, portal/.tracker/issues/f0396/acceptance/place.spec.luau, portal/.tracker/issues/f0396/experiments/prototype.patch, portal/.tracker/issues/f0396/experiments/mutants.py, portal/.tracker/issues/f0396/harvest.md)

## Round 1 resolution
- **F1 (closed)**: `experiments/prototype.patch` and `experiments/mutants.py` were built and run under `./zn run --time 240`: `./zn promote-check f0396` passed against the prototype's real `StartLevel`, `PickmanBests`, and `LevelPicker` modules, all 4 `f0396` acceptance specs plus all 19 promoted `f0205`, `f0206`, and `f0208` specs passed on the prototype (proving `Overrides: none`), and all 14 rows in `### Rules and mutants` (`M01`–`M14`) failed on assertions and are recorded as `run` in `f0396.md`.
- **F2 (closed)**: `acceptance/place.spec.luau` replaced the vacuous string-stripped `boots` helper with `starts` and `bootOrder` runtime spy runners, verifying that `Main.server` boots `PickmanBests.start()` once and `Main.client` boots `LevelPicker.start()` once after `CarouselView.start()` and `PlayButtons.start()`, with `M13` and `M14` verifying both assertions fail when mutated.

Verdict: approve
