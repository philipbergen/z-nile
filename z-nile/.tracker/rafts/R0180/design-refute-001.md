# Answers to design review 001 (R0180)

The review read `[c0462@470586c1461e, c0466@a91adab04c82]`. All three findings are accepted. `c0462` landed in `R0182` on `origin/main` (#870) and was dropped from `R0180` during sync per `z-raft` §5 Conflicts, leaving `R0180` with `[c0466]` (`[c0466@a91adab04c82]`). F2 and F3 are fixed in the updated `R0180.md`.

### F1 [high] `c0462` is already rafted in `R0182` on `origin/main`: `c0462` dropped
Merged `origin/main`, took `origin/main`'s `raft: R0182` in `c0462.md` per `z-raft` §5 Conflicts, and removed `c0462` from `R0180.md` (`issues: [c0466]`, `grouped: [c0466@a91adab04c82]`, `tributary: worker`, `title: Automate spend and preflight hooks`, `slug: automate-spend-and-preflight-hooks`).

### F2 [high] `R0180.md`'s two-layer landing procedure fails `done` and `restack` on Layer 1: fixed
With `c0462` dropped from `R0180`, removed `c0462`'s top-layer `vacuous-exempt -- --write` landing procedure from `R0180.md`, and listed all four of `c0466`'s acceptance specs (`autospend`, `docs`, `preflight`, `wiring`) in the `R0182` note under `## Cross-raft waits` and `## Risks & rollback`.

### F3 [low] `R0180.md`'s `Theme` escapes backticks, truncates the second ruling, and omits `Decisions quoted:`: fixed
Copied `c0466.md:43, 208-209` verbatim into `R0180.md`'s `## Theme` with unescaped backticks (verified with `git grep -F`).
