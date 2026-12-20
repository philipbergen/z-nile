# Trace: R0367

Commit: 290c43e05ed632b55dd0305472c8fd8bb3db7368

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0214:P1: The user, 2026-10-31: "I want to branch out into multiple games, they will each have their own directory in the project: first person snake, first person asteroids. I also want a new project for a landing portal where you can scroll between the games and see the highscores for each, the same cost model remains but it shoudl show 5 robux for each game witha slash through showing it is currently on sale for 1 robux. highscores shoudl show how many revives were used. I want you to design a full fun playable game for both of those two new game ideas. I also want both snake and asteroids to be a two player game, snakes can even be n-player up to a high number just make the wold bigger. Snakes should have maps that once you have reached a certain length the game ends and we move to a new map, the first is empty, then one wall somewhere in the middle, then two, then three and so on. The walls can be vertical and horizontal but do not connect. for asteroids we could have a two player version where each player is attacking the aliens from opposing sides. You can shoot each other's barriers. the aliens would then come in from the side and and split into two groups that move toward either player". Then: "Add a third game first person asteroids." Decided with the user (2026-10-31): the 2-player aliens game is pure Space Invaders (`invaders`); Asteroids is its own game (`asteroids`); one Roblox experience with the portal as start place, replacing pickman's lobby; every board shows revives used; one free game per hour per game. |  |  |  |
| f0214:P2: The approved design is `snake/.tracker/game-design.md`, section **Game design: Snake (`snake/`)** (c0183). This issue owns these parts of it, as they are said there: **Movement** ("Boost") and **Food** ("Golden apple" and "Crumbs"). The rest of it belongs to other issues (c0190's ownership table), listed under Non-goals. |  |  |  |
| f0214:P3: What should happen: |  |  |  |
| f0214:P4: Boost (double speed, sheds a segment every 0.5 s, never below 4), golden apples (+3, every 20 s for 6 s) and crumbs from a dead snake's body. |  |  |  |
| f0214:AC1: boost doubles speed (2× map speed) via half-steps, sheds 1 tail segment into a crumb every 0.5 s while above length 4 (never below 4), preserves `shedTimer` on release, validates inputs, handles half-step collisions, and is frame-rate independent (`acceptance/boost.spec.luau`). |  |  |  |
| f0214:AC2: golden apple spawns on a free tile every 20 s for 6 s, gives +3 length and `50 × map` points when eaten by a survivor, pauses during MAP CLEAR, resets on map start, handles a full board cleanly, and is frame-rate independent (`acceptance/golden.spec.luau`). |  |  |  |
| f0214:AC3: crumbs drop on every other segment (indices 1, 3, 5, ...) when a snake dies in a shared arena (not in solo), give +1 length and 5 points flat, stay disjoint from apples/golden/walls/snakes, clear under respawned bodies, and reset on map start (`acceptance/crumbs.spec.luau`). |  |  |  |
| f0214:AC4: boost, golden apples, and crumbs work together in a 4-snake game over 60 s and in combined boost+golden+crumb scenarios with all board invariants intact (`acceptance/integration.spec.luau`). |  |  |  |
| f0214:AC5: None: every rule is deterministic and verified by acceptance specs. |  |  |  |
| f0214:AC6: None in this issue: no Roblox adapter is touched. Visuals/audio for boost, golden apples, and crumbs belong to f0213. |  |  |  |

## Source files

| file | claims |
|---|---|
| snake/src/shared/Logic/World/init.luau |  |
