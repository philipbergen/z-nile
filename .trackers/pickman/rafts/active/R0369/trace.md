# Trace: R0369

Commit: 0bf6abeddd13365ac88782fb2a9e233333a6b5bd

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0235:P1: Power pills are hard to find from the floor. When the player is jumping (including the elevated wait of f0234), power pill locations should be visible, so the player can plan a route to them. |  |  |  |
| f0235:S1: While airborne, mark each remaining power pill so it is visible from the jump height (e.g. a tall beacon or marker seen over walls). |  |  |  |
| f0235:AC1: A power pellet's beacon (`View.beacon`, `View.BEACON`) stands on its tile centre, a pillar from the pellet's centre to `BEACON.top`. |  |  |  |
| f0235:AC2: It is about the pellet's width, and at most half a corridor. |  |  |  |
| f0235:AC3: It is see-through, with transparency in (0, 0.5]. |  |  |  |
| f0235:AC4: It rises at least 8 studs over the walls, 4 over the ghosts and 1 over the eye at a jump's top. |  |  |  |
| f0235:AC5: On the classic maze, from a jump's top at the farthest (tile, power pellet) pair, its part over the walls is at least 6 px tall and 1.5 px wide on a 320 px tall screen at the game's field of view. |  |  |  |
| f0235:AC6: `View.elevated(eye)` is true exactly when the eye is a finite number strictly over the wall tops. |  |  |  |
| f0235:AC7: Over a hop and a long hop it is true exactly where `Hop.rise > Hop.CLEARANCE`, and an eye held at a jump's top stays elevated. |  |  |  |
| f0235:AC8: `View.beacons` keys every power slot and only those. Each is true exactly when that pellet is present, the eye is elevated, and the eye's place is not strictly within `BEACON.clear` (between 1 and 2) tiles of it. A nil place is near nothing. |  |  |  |
| f0235:AC9: PelletView, run from its real source, builds a hidden, neon, non-colliding `Beacon` in the pellets' colour for each power pellet, at `View.beacon`. Each frame it shows the beacons `View.beacons` gives for the eye and place its getters return: |  |  |  |
| f0235:AC10: none standing, and none before an eye; |  |  |  |
| f0235:AC11: all the remaining ones at a jump's top, for as long as it is held; |  |  |  |
| f0235:AC12: a change on the next frame when a power pellet is eaten or brought back; |  |  |  |
| f0235:AC13: the beacon near the eye hidden along a hop down its corridor, and shown again past it; and |  |  |  |
| f0235:AC14: none after landing. |  |  |  |
| f0235:AC15: It writes only beacons whose state changed. The beacons keep `View.beacon`'s size and place on every frame. The pellets and their pulse stay as before, and a rebuilt maze lights its own beacons. |  |  |  |
| f0235:AC16: The real Camera's `Camera.eye()` is the height its CFrame was built at, on every frame: nil before a snapshot, standing on the ground, and `eyeHeight + Hop.RISE` at a hop's top. It is the drawn height through a hop and a long hop, step by step, and `Camera.pose()` is the drawn place. |  |  |  |
| f0235:AC17: Main starts PelletView with `Camera.eye` and `Camera.pose`, before Ready. |  |  |  |
| f0235:AC18: PelletView calls both getters in its render step, uses `View.elevated` and `View.beacons`, reads no camera, keeps no hop and sends nothing. |  |  |  |
| f0235:AC19: Logic stays engine-free and every dependency is declared (`tests/meta/architecture.spec.luau`). |  |  |  |
| f0235:AC20: `pickman/.tracker/game-design.md` has exactly one *Power pellet beacons* (f0235) bullet, after *Glows* (f0102). It is a **(prep)** decision the user may veto. It says: |  |  |  |
| f0235:AC21: what the beacons are for: power pellets hard to find from the floor, while jumping, f0234's wait included; |  |  |  |
| f0235:AC22: the numbers: 3 studs wide, up to 20 studs, the pellets' colour, 30% see-through; |  |  |  |
| f0235:AC23: when they show: the drawn eye above the wall tops, never standing, none within 1.5 tiles; |  |  |  |
| f0235:AC24: how they follow the pellets: eaten, pellets back; and |  |  |  |
| f0235:AC25: that f0236's glow must be clearly distinct. |  |  |  |
| f0235:AC26: `pickman/.tracker/architecture.md`'s View row names the beacons (f0235). |  |  |  |
| f0235:AC27: None. |  |  |  |
| f0235:AC28: OC1: In Studio, play the game place and hop at the start. Four pale pink pillars stand over the walls at the power pellets, seen across the maze, and they go when the eye drops under the walls. Eat one power pellet and hop: three show. Hop down a corridor through a power pellet: its pillar is gone while you pass it, with no flash. While standing, none show. |  |  |  |
| f0235:AC29: OC2 (once f0234 is in): during the wait at a jump's top, the beacons show for the whole wait, and go as the player comes down. |  |  |  |

## Source files

| file | claims |
|---|---|
| pickman/src/client/Camera.luau |  |
| pickman/src/client/Main.client.luau |  |
| pickman/src/client/PelletView.luau |  |
| pickman/src/shared/Logic/View/init.luau |  |
