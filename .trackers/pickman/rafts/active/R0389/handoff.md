## 2026-12-21, c0726, stop
### Decided and why
- Applied `experiments/narrowing.patch` (`b36dbf60f`) and `./zn check c0726` passed 3/3 (`AC1`, `AC2`, `AC3`).
- `./zn finish c0726` failed `selene` with 1 warning: `pickman/tests/acceptance/c0228/walls.spec.luau:461:10: warning[shadowing]: shadowing variable moved` (pre-existing `local moved = { at(3, 2), at(25, 6) }` shadowed the top-level `local moved = require("@tests/lib/moved")` introduced by `narrowing.patch`).
- Because `c0726/acceptance/narrowed.spec.luau` is sequestered and pins `walls.spec.luau` by exact SHA-256, stopped cleanly so `z-design` updates `narrowing.patch` (rename line 461 `moved` -> `movedWalls` or top-level `moved` -> `movedLib`), re-pins `narrowed.spec.luau`, and re-verifies `selene` on the full `pickman/tests` tree.

### Done and left
- Done: `R0389` started; `narrowing.patch` applied (`b36dbf60f`); `AC1`, `AC2`, `AC3` all passed.
- Left: fix `selene` shadowing warning at `walls.spec.luau:461` in `z-design`, re-pin `c0726/acceptance/narrowed.spec.luau`, re-ready and finish `c0726`.

### Key files
- `pickman/tests/acceptance/c0228/walls.spec.luau:461`
- `.trackers/pickman/issues/active/c0726/experiments/narrowing.patch`
- `.trackers/pickman/issues/active/c0726/acceptance/narrowed.spec.luau`

### Tried and failed
- `./zn finish c0726` -> `selene` failed: `warning[shadowing]: shadowing variable moved` at `walls.spec.luau:461:10`.
