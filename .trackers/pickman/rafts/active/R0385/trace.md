# Trace: R0385

Commit: ec4793b5e2d50fe56514f1258ee7a76e41f41efb

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0236:P1: While jumping, the player should see a glow that indicates where regular pills can be found (e.g. regions with pills remaining), helping route planning. The glow must be clearly distinct from the power-pill indicator of f0235 in colour and shape, so the two are never confused. | .trackers/pickman/issues/active/f0236/f0236.md:42 | .trackers/pickman/issues/active/f0236/acceptance/glow.spec.luau:64 (groups every regular pellet of the classic maze once, and excludes every power pellet) | pickman/src/shared/Logic/View/init.luau:378 |
| f0236:S1: Airborne-only glow over areas holding regular pills; distinct hue and form from the power-pill markers. | .trackers/pickman/issues/active/f0236/f0236.md:42 | .trackers/pickman/issues/active/f0236/acceptance/pellets.spec.luau:275 (stays hidden before an eye and while standing, and shows at a jump's top) | pickman/src/client/PelletView.luau:123 |
| f0236:S2: Idea: dim as pills are eaten so it also shows progress. | .trackers/pickman/issues/active/f0236/f0236.md:46 | .trackers/pickman/issues/active/f0236/acceptance/rule.spec.luau:48 (dims linearly as regular pills are eaten and hides completely at zero remaining) | pickman/src/shared/Logic/View/init.luau:433 |
| f0236:AC1: `View.PILL_GLOW` and `View.pillGlowRegions` group only regular pellets into `7×7`-tile symmetric flat horizontal slabs just over the walls, distinct in colour and shape from f0235's beacons, walls, ghosts, danger ring and blaster cyan, and visible across the classic maze. | .trackers/pickman/issues/active/f0236/f0236.md:42 | .trackers/pickman/issues/active/f0236/check.sh:12 | pickman/src/shared/Logic/View/init.luau:366 |
| f0236:AC2: `View.pillGlows` returns `1` when not elevated, empty, zero-slot or strictly inside the padded footprint, treats `nil`/non-finite poses as inside none and missing entries as absent, ignores power pellets, and dims linearly with remaining regular-pellet share. | .trackers/pickman/issues/active/f0236/f0236.md:46 | .trackers/pickman/issues/active/f0236/check.sh:13 | pickman/src/shared/Logic/View/init.luau:433 |
| f0236:AC3: `PelletView` builds a sibling `"PillGlows"` model with hidden neon non-colliding non-pulsing `"PillGlow"` slabs in `View.PILL_GLOW.color`, applies `View.pillGlows` each frame, dims and restores with regular pellets, hides inside the padded edge, skips unchanged writes, leaves pellets and beacons untouched, and lights rebuilt mazes. | .trackers/pickman/issues/active/f0236/f0236.md:107 | .trackers/pickman/issues/active/f0236/check.sh:14 | pickman/src/client/PelletView.luau:86 |
| f0236:AC4: `PelletView` uses `View.pillGlowRegions`, `View.pillGlows` and `View.PILL_GLOW`, keeps f0109's `COLOR` declaration and f0235's `start(eye, pose)` contract, reads no camera, keeps no hop and sends nothing. | .trackers/pickman/issues/active/f0236/f0236.md:107 | .trackers/pickman/issues/active/f0236/check.sh:15 | pickman/src/client/PelletView.luau:123 |
| f0236:AC5: Logic stays engine-free and every dependency is declared (`tests/meta/architecture.spec.luau`). | .trackers/pickman/issues/active/f0236/f0236.md:116 | .trackers/pickman/issues/active/f0236/check.sh:16 | pickman/src/shared/Logic/View/init.luau:366 |
| f0236:AC6: `pickman/game-design.md` has one **(prep)** *Regular pill glows* (f0236) bullet after *Power pellet beacons* (f0235) with its purpose, numbers, distinctness, airborne-only rule, dimming, clearance and pellets-back restoration; `pickman/architecture.md`'s View row names f0236. | .trackers/pickman/issues/active/f0236/f0236.md:40 | .trackers/pickman/issues/active/f0236/check.sh:17 | pickman/src/shared/Logic/View/init.luau:366 |
| f0236:AC7: None. | .trackers/pickman/issues/active/f0236/f0236.md:478 | .trackers/pickman/issues/active/f0236/check.sh:12 | pickman/src/shared/Logic/View/init.luau:366 |
| f0236:AC8: OC1: In Studio, play the game place and jump at the start (and during f0234's wait once in). Twenty flat glowing emerald sheets sit just over the walls over the areas holding regular pills, clearly distinct in colour and shape from the tall pale-pink power-pill pillars punching up past them. Standing on the floor, none show. Eat pills in one region and jump again: its glow is visibly dimmer than untouched regions, and vanishes when that region is cleared. Hop across a region edge: its glow hides before the eye enters it and returns after leaving. | .trackers/pickman/issues/active/f0236/f0236.md:481 | .trackers/pickman/issues/active/f0236/acceptance/pellets.spec.luau:246 (builds a sibling PillGlows model with one hidden neon non-colliding PillGlow per region) | pickman/src/client/PelletView.luau:86 |

## Source files

| file | claims |
|---|---|
| pickman/src/client/PelletView.luau | f0236:S1, f0236:AC3, f0236:AC4, f0236:AC8 |
| pickman/src/shared/Logic/View/init.luau | f0236:P1, f0236:S2, f0236:AC1, f0236:AC2, f0236:AC5, f0236:AC6, f0236:AC7 |
