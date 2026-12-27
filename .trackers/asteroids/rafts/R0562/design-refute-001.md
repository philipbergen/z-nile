# Refute 001: R0562 (design-review-001)

All three findings are accepted and fixed directly in `R0562.md` and `R0562/check.sh` without modifying either member's design (`f0222` or `f0223`):

- **F1 (accepted, fixed):** Updated `R0562.md` §Whole-raft design item 3 (bullets 2–3) and §Risks & rollback to:
  1. Call `Submits.ready(pid, player)` only in the allowed-to-play branch (never on `"back"` outside Studio).
  2. Drive `Outcome.tick(o)` and `Submits.step(pid, events, here)` from a dedicated fixed 60 Hz (`1 / Outcome.TICK_RATE`) accumulator in `asteroids/src/server/init.luau`, clamped to `CockpitSession.MAX_DT = 0.1` and `CockpitSession.MAX_TICKS_PER_STEP = 6`.
  3. Order each `Heartbeat(dt)` as: `CockpitSession.step(session, dt)` → `Outcome.onRunOver` (solo and per-player pair using `m.wave`) → outcome accumulator (`Outcome.tick` + `Submits.step`) → clone `snap.outcome` onto every emission before firing `Snapshot:FireClient` (plus post-`doneSent` outcome-change pushes).
- **F2 (accepted, fixed):** Extended `R0562/check.sh` `RC2` and `R0562.md` §Exit criteria `RC2` to require `Submits.start`, `Submits.step`, `Revives.start`, `Returns.start`, `Outcome.onRunOver`, `Outcome.tick`, and `Outcome.leave` in `src/server/init.luau`, and `Input.start`, `View.start`, `ReturnView.start`, `OfferView.start`, `Outcome.overlay`, `ReturnView.show`, and `OfferView.show` in `src/client/init.luau` (keeping the `Input.start` < `ReturnView.start` < `OfferView.start` ordering check).
- **F3 (accepted, fixed):** Updated `R0562.md` §Whole-raft design item 1 to state that layer 2 (`f0223`) leaves `CockpitSnapshot` untouched (outside `f0223`'s `Touched modules`) and delivers solo revives to the client via `snap.outcome.revives`.

No open findings remain.
