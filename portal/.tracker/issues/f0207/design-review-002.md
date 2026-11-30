# Review 002: f0207 (design mode)
Inputs: 5a6fc3448 (`portal/.tracker/issues/f0207/f0207.md`, `portal/.tracker/issues/f0207/design-review-001.md`, `portal/.tracker/issues/f0207/design-refute-001.md`, `portal/.tracker/issues/f0207/harvest.md`, `portal/.tracker/issues/f0207/check.sh`, `portal/.tracker/issues/f0207/acceptance/{timer,server,client}.spec.luau`, `portal/.tracker/issues/f0207/experiments/{prototype.patch,mutants.py}`, `portal/.tracker/architecture.md`)

## Round 1 resolution check

- **F1 [high] (closed)**: `portal/.tracker/issues/f0207/experiments/prototype.patch` and `portal/.tracker/issues/f0207/experiments/mutants.py` were added and verified in a standalone `--no-hardlinks` temp clone (`./zn promote-check f0207` passes with `PROMOTE-CHECK: OK`, all 3 `f0207` acceptance specs plus all 12 promoted `f0205` and `f0208` specs pass on the prototype confirming `Overrides: none`, and all 17 mutants `M01`–`M17` are killed on assertions). `E3` documents how `DEFAULT_NEXT_FREE = "Next free " .. string.lower("GAME") .. " in"` satisfies `tests/meta/architecture.spec.luau`'s raw-text scan of `src/shared/Logic/Card/init.luau`, and all 17 rows in `### Rules and mutants` are recorded as `run`.
- **F2 [medium] (closed)**: `f0207.md` (`### Client adapter flow` step 4, `### Rules and mutants` row 17, and `## Implementation steps` step 5) specifies that `draw(gui)` captures `local now = os.clock()` and delegates badge rendering for every card to `drawBadge(entry.name, now)`. `portal/.tracker/issues/f0207/acceptance/client.spec.luau` (`"preserves the ticking countdown and local expiry badge across carousel scroll and resize"`) and `M17_draw_ignores_drawBadge` in `experiments/mutants.py` pin this behavior across both scroll and resize mid-countdown and after local expiry.
- **F3 [low] (closed)**: `## Implementation steps` step 1 in `f0207.md` confirms `portal/.tracker/architecture.md`.
- **Harvest**: `portal/.tracker/issues/f0207/harvest.md` covers all three Round 1 findings with `(erred z-design)` against `when: design` lessons; `./zn lessons --check`, `./zn lessons --uncovered f0207`, and `./zn lessons --unattributed f0207` all pass.

Verdict: approve
