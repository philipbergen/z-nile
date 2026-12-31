# Trace: R0605

Commit: d50d20baa0d8edd5b71569d794fe1dc77e4c7846

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0204:P1: The user, 2026-10-31: "I want to branch out into multiple games, they will each have their own directory in the project: first person snake, first person asteroids. I also want a new project for a landing portal where you can scroll between the games and see the highscores for each, the same cost model remains but it shoudl show 5 robux for each game witha slash through showing it is currently on sale for 1 robux. highscores shoudl show how many revives were used. I want you to design a full fun playable game for both of those two new game ideas. I also want both snake and asteroids to be a two player game, snakes can even be n-player up to a high number just make the wold bigger. Snakes should have maps that once you have reached a certain length the game ends and we move to a new map, the first is empty, then one wall somewhere in the middle, then two, then three and so on. The walls can be vertical and horizontal but do not connect. for asteroids we could have a two player version where each player is attacking the aliens from opposing sides. You can shoot each other's barriers. the aliens would then come in from the side and and split into two groups that move toward either player". Then: "Add a third game first person asteroids." Decided with the user (2026-10-31): the 2-player aliens game is pure Space Invaders (`invaders`); Asteroids is its own game (`asteroids`); one Roblox experience with the portal as start place, replacing pickman's lobby; every board shows revives used; one free game per hour per game. |  |  |  |
| c0204:P2: The approved design is `arcade/.tracker/architecture.md` (c0183). This issue owns these parts of it, as they are said there: **Technical skeleton**, "Pickman migrates one feature at a time", for Rng, Pad, Touch and Look. The rest of it belongs to other issues (c0190's ownership table), listed under Non-goals. |  |  |  |
| c0204:P3: What should happen: |  |  |  |
| c0204:P4: Pickman uses arcade's Rng, Pad, Touch and Look cores; its own copies of the generic parts are deleted; no behaviour change. |  |  |  |
| c0204:AC1: `Ghosts/Rng.luau` and Park-Miller math are deleted from Logic, `draw`/`draws` are injected into `Ghosts`/`Blaster`/`Picks`/`Session`, and `Sessions.luau` wires `Arcade/Logic/Rng`. |  |  |  |
| c0204:AC2: Duplicate generic helpers are deleted from `Pad`, `Touch`, and `View`, `Touch.track` injects `Pad.steer`/`steerStart`, and Pickman-specific maps and `d0149` `point` remain. |  |  |  |
| c0204:AC3: Built place mounts `Arcade.Logic.{Rng,Pad,Touch,Look}`, all seven adapters require them, `Ghosts.Rng` is absent, and `pickman/architecture.md` records `c0204`. |  |  |  |
| c0204:AC4: `tests/meta/architecture.spec.luau` passes (Logic stays engine-free, every require resolves, Logic stays inside its home, every dependency is declared, and every feature has unit specs). |  |  |  |
| c0204:AC5: Updated unit, place, and scenario specs pass on the new draw/steer/look wiring. |  |  |  |
| c0204:AC6: None. |  |  |  |
| c0204:AC7: OC1: Play one run in Studio (desktop keyboard + mouse, gamepad, and device-emulator touch): verify WASD/arrows/mouse look, gamepad left-stick turns and right-stick look, touch steer circle, look circle (pull to look + tap to hop), FIRE/PICK buttons, ghost wandering, blaster drops, and wall picks behave identically to before. |  |  |  |

## Source files

| file | claims |
|---|---|
| pickman/src/client/Camera.luau |  |
| pickman/src/client/Controls.luau |  |
| pickman/src/client/GhostView.luau |  |
| pickman/src/client/HudView.luau |  |
| pickman/src/client/Pads.luau |  |
| pickman/src/client/Sticks.luau |  |
| pickman/src/server/Sessions.luau |  |
| pickman/src/shared/Logic/Blaster/init.luau |  |
| pickman/src/shared/Logic/Ghosts/Rng.luau |  |
| pickman/src/shared/Logic/Ghosts/init.luau |  |
| pickman/src/shared/Logic/Pad/init.luau |  |
| pickman/src/shared/Logic/Picks/init.luau |  |
| pickman/src/shared/Logic/Session/init.luau |  |
| pickman/src/shared/Logic/Touch/init.luau |  |
| pickman/src/shared/Logic/View/init.luau |  |
| pickman/tests/lib/fakeengine.luau |  |
| pickman/tests/lib/rng.luau |  |
