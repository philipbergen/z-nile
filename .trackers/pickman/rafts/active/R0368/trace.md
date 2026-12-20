# Trace: R0368

Commit: cdc8cd8e67bf69ae4adc806af675df9882be38c4

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0234:P1: While the game waits to start, and at the start of each new life, the player stands on the floor and sees little. They should instead be elevated at the top of a jump arc (as if at the apex of a jump), with the view held there, and be able to look around freely, so the maze is surveyed before play begins. When play starts (or the life begins) the player comes down into the normal game. |  |  |  |
| f0234:S1: Hold the player at the apex of a jump arc during the pre-start wait and the new-life wait; look controls stay live. |  |  |  |
| f0234:S2: Ends with a smooth drop (or the existing start) into play. |  |  |  |
| f0234:AC1: `Hop.held(playAt, t)` is `Hop.RISE` until half a hop (`Hop.TICKS / 2` steps) before `playAt`, then `Hop.rise` of an ordinary hop landing at `playAt` (0.75 × `Hop.RISE` three steps out), never rising and moving at most a hop's own landing rate, 0 from `playAt` on, and 0 for a nil or non-finite input. |  |  |  |
| f0234:AC2: `View.readyEnd(last, play, tick)` is `tick + play.timer` for a "ready" frame and `last` for any other or a non-finite one; over a real `Session.GAME_CONFIG` run it names the tick of the first frame in play after the run's start, a new life, a new level and a new run, and no pause frame carries a hop, even with Hop pressed in it or a hop under way when the pause began. |  |  |  |
| f0234:AC3: Camera's real source on a stub engine, fed a real run's frames as Main feeds them: the eye is `eyeHeight + Hop.RISE` from the run's first frame and through the pause, equals `eyeHeight + Hop.held` at the shown tick through the landing, stands at `eyeHeight` once the first step in play is shown, never rises again; after a death it is on the ground while dying and at the top in the new life's pause, landing as play resumes; the right stick, a held arrow key and the mouse turn the view at the top; a hop in play lifts the eye by `Hop.rise`; the height at one clock is the same at 30 and 240 frames a second. |  |  |  |
| f0234:AC4: Main calls `Camera.ready(frame.play, frame.tick)`; Camera defines `Camera.ready`, uses `View.readyEnd` and `Hop.held`, and never calls `FireServer`; game-design.md has the `- **Waiting at the top** (f0234` bullet naming READY, free look, the landing and the server; architecture.md's Hop row names f0234. |  |  |  |
| f0234:AC5: the promoted camera pins still pass: f0101's place.spec and f0126's adapters.spec. |  |  |  |
| f0234:AC6: Logic stays engine-free and every dependency is declared (`tests/meta/architecture.spec.luau`). |  |  |  |
| f0234:AC7: None. |  |  |  |
| f0234:AC8: OC1 (Studio or Beta, desktop): start a game. Through READY! the view is high above the walls and still; the mouse and the arrow keys look around the maze (look down to see the ghost house); just before play the view drops like the end of a jump and the player sets off on the floor. No jolt at landing. |  |  |  |
| f0234:AC9: OC2: lose a life. The death plays on the floor; at the new READY! the view is at the spawn, high again, and lands as play resumes. Clear a level (ten picks): the new level's READY! is high too. |  |  |  |
| f0234:AC10: OC3 (a phone): during READY! a touch look turns the view at the top, and the view still lands as play starts. |  |  |  |

## Source files

| file | claims |
|---|---|
| pickman/src/client/Camera.luau |  |
| pickman/src/client/Main.client.luau |  |
| pickman/src/shared/Logic/Hop/init.luau |  |
| pickman/src/shared/Logic/View/init.luau |  |
