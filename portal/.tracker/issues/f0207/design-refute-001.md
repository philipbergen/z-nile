# Design Refute 001 — f0207

### F1 [high] — Prototype, `promote-check`, `f0205`/`f0208` compatibility, and 17/17 mutation check
- **Disposition**: accept
- **Changes made**:
  1. Built `portal/.tracker/issues/f0207/experiments/prototype.patch` implementing the exact `Card/init.luau`, `Cards.luau`, and `CarouselView.luau` changes (`stylua --check` and `selene` clean).
  2. Added and ran `portal/.tracker/issues/f0207/experiments/mutants.py` via `./zn run --time 240` in a `--no-hardlinks` temp clone:
     - Verified `./zn promote-check f0207` passes with strict type-checking against the prototype's exported `Card` types.
     - Verified all 3 `f0207` acceptance specs (`timer`, `server`, `client`) AND all promoted `f0205` and `f0208` acceptance specs pass on the prototype, proving `Overrides: none`.
     - Verified all 17 mutants (all 16 original rows plus `M17_draw_ignores_drawBadge` for F2) are killed on assertions (`17/17`).
  3. Recorded the prototype, `promote-check`, and mutation results in `## Unknowns & experiments` and updated every row in `### Rules and mutants` to `run`.

### F2 [medium] — `draw(gui)` delegates badge rendering to `drawBadge(entry.name, os.clock())`
- **Disposition**: accept
- **Changes made**:
  1. Updated `### Client adapter flow` in `f0207.md` (step 4) to specify that `draw(gui)` captures `local now = os.clock()` and calls `drawBadge(entry.name, now)` for every card so carousel scroll (`act`) and viewport resize (`AbsoluteSize`) preserve the live countdown and local `"FREE GAME READY"` flip.
  2. Added `"preserves the ticking countdown and local expiry badge across carousel scroll and resize"` to `portal/.tracker/issues/f0207/acceptance/client.spec.luau`, added the corresponding row to `### Rules and mutants`, and killed `M17_draw_ignores_drawBadge` in `experiments/mutants.py`.

### F3 [low] — Confirm `portal/.tracker/architecture.md` in `## Implementation steps`
- **Disposition**: accept
- **Changes made**: Added step 1 in `## Implementation steps` (`f0207.md`) to confirm `portal/.tracker/architecture.md` (updated in prep) reflects `Card`'s timer API and `Cards`/`CarouselView` countdown flow.
