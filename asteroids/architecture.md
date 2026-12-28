# Asteroids architecture

c0184 scaffolds this home and c0185 gates code shared across homes. Shared code comes from the `arcade` library (`arcade/.tracker/architecture.md`). This file grows with the project's designs.

## Features

| feature | what it is | from |
|---|---|---|
| `Field` | the wrap-around field: wrapping, the shortest vector across the wrap, headings, a moving point's sweep against a circle | f0220 |
| `Ship` | one ship's flight: the fixed turn, thrust, drag and top speed | f0220 |
| `Rocks` | the three rock sizes, their points and speeds, and the split | f0220 |
| `Saucers` | the large and small saucer, their waits, crossing, course changes and aim | f0220 |
| `Pilot` | one player's ship and its life: on the field, in hyperspace or lost; protection, the respawn, the jump and its roll, the controls, the shots it fires, lives, score and extra lives | f0220 |
| `Classic` | one player's run: itself the player's `Pilot`, with the rocks, the saucer, the waves and the order of a tick | f0220 |
| `TwoPlayer` | two ships on one field: the shared rocks, saucer and waves through `Classic`'s run-wide steps, each player's own `Pilot` (with a home), score, lives and revives, the bounce, friendly fire's switch and the lone survivor | f0221 |
| `Tiling` | wrap-around 3x3 tiled copies at true shortest distance around the viewer ship, culling, sorting/capping, and deterministic unwrapped 3-D rock tumble angles | f0222 |
| `Radar` | round top-down radar projecting wrapped blips rotated to the ship's heading with unit-circle clamping | f0222 |
| `RearDanger` | rear-danger screen-edge glow alert for threats closing in from behind across the wrap using relative velocity and threat weights | f0222 |
| `CockpitInput` | keyboard, gamepad (`steer.held`), and 5 bottom-region touch buttons with open look halves and `TestPurchase` priority gating | f0222 |
| `CockpitSnapshot` | JSON-safe solo and pair snapshots (optional `ship.revives` and 9-field `outcome`), respawn flicker, wrap-aware interpolation, and `isSafe` validation | f0222 |
| `CockpitSession` | fixed 60 Hz server session coordinator for solo runs and one shared pair match, per-seat throttling, coalescing, ready gating, ghost-free pair timeout, and revive resume | f0222 |
| `Outcome` | pure leaf state machine for one player's post-run revive offer, countdown hold, 30 s receipt wait, decline, leave-immediate submission, refusal, priorities (`2400`/`2600`), overlay text, keys, and rank/miss view | f0223 |

Asteroids is mounted in the shared game place (`f0550`) via `portal/games.project.json`, `portal/src/games/server/Main.server.luau`, and `portal/src/games/client/Main.client.luau` (`ReplicatedStorage.Asteroids` with `Remotes/{Ready,Input,Snapshot}`, `ServerStorage.Games.asteroids`, `ReplicatedStorage.Games.asteroids`).

## Allowed dependencies

One `Consumer -> Provider` per line.

```deps
Ship -> Field
Rocks -> Field
Saucers -> Field
Pilot -> Field
Pilot -> Ship
Classic -> Field
Classic -> Pilot
Classic -> Ship
Classic -> Rocks
Classic -> Saucers
TwoPlayer -> Classic
TwoPlayer -> Field
TwoPlayer -> Ship
Tiling -> Field
Radar -> Field
RearDanger -> Field
CockpitSnapshot -> Field
CockpitSnapshot -> Classic
CockpitSnapshot -> TwoPlayer
CockpitSession -> Classic
CockpitSession -> TwoPlayer
CockpitSession -> Pilot
CockpitSession -> CockpitSnapshot
```
