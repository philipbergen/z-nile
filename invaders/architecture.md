# Invaders architecture

c0184 scaffolds this home and c0185 gates code shared across homes. Shared code comes from the `arcade` library (`arcade/.tracker/architecture.md`). This file grows with each design.

## Features
| feature | what it is | issue |
|---|---|---|
| `Logic/Formation` | the 5 x 11 aliens and their march (step, advance, reverse, the wait read from the live count) | f0216 |
| `Logic/Barriers` | the four bunkers of 8 x 6 blocks, eroded by shots from either side and erased by aliens | f0216 |
| `Logic/Mystery` | the ship across the far end: its timer, its crossing and its value table | f0216 |
| `Logic/Classic` | one player's game: cannon, shots, lives, score, waves, invasion and the revive's restart; composes the three above | f0216 |
| `Logic/TwoPlayer` | the two-player match: the field's two frames, the fly-in, shots across the field, the ship at the midline, the wave's end, revive and retire; each player's half a Classic run | f0217 |
| `Logic/CannonInput` | pure keyboard, gamepad, and touch input state plus touch layout bounds for the cannon view | f0218 |
| `Logic/FieldRadar` | 2-D field to 3-D world projection, top-down radar normalization, and cannon-seat camera framing | f0218 |
| `Logic/BeatCue` | 4-note march beat timing/cycling, viewer event filtering, mystery loop, and hit flash state | f0218 |
| `Logic/CannonSnapshot` | compact bitstring snapshot encoding, viewer-frame projection, box helpers, and JSON-safety validation | f0218 |
| `Logic/CannonSession` | server-authoritative solo and pair session coordinator at fixed 60 Hz with ghost-free start and FlyOff retire | f0218 |
| `Logic/RunEnd` | pure post-game-over revive offer, pre-arrival death hold, bounded receipt wait, board submit/retire events, and portal return state machine | f0219 |

The field is 2-D (game-design.md, The field and view): `x` across, `d` the depth from the base line (the cannon's line, `d = 0`) to the far end, in whole field units. The view (f0218) maps `x` and `d` to the world.

## Allowed dependencies

One `Consumer -> Provider` per line.

```deps
Classic -> Formation
Classic -> Barriers
Classic -> Mystery
TwoPlayer -> Classic
TwoPlayer -> Formation
TwoPlayer -> Barriers
TwoPlayer -> Mystery
CannonSnapshot -> Formation
CannonSnapshot -> Barriers
CannonSnapshot -> Mystery
CannonSnapshot -> Classic
CannonSnapshot -> TwoPlayer
CannonSession -> Classic
CannonSession -> TwoPlayer
CannonSession -> CannonSnapshot
```
