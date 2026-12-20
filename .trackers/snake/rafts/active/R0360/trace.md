# Trace: R0360

Commit: 557121cec6d69d0d5e50e8361453904a2d1efd5a

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0211:P1: The user, 2026-10-31: "I want to branch out into multiple games, they will each have their own directory in the project: first person snake, first person asteroids. I also want a new project for a landing portal where you can scroll between the games and see the highscores for each, the same cost model remains but it shoudl show 5 robux for each game witha slash through showing it is currently on sale for 1 robux. highscores shoudl show how many revives were used. I want you to design a full fun playable game for both of those two new game ideas. I also want both snake and asteroids to be a two player game, snakes can even be n-player up to a high number just make the wold bigger. Snakes should have maps that once you have reached a certain length the game ends and we move to a new map, the first is empty, then one wall somewhere in the middle, then two, then three and so on. The walls can be vertical and horizontal but do not connect. for asteroids we could have a two player version where each player is attacking the aliens from opposing sides. You can shoot each other's barriers. the aliens would then come in from the side and and split into two groups that move toward either player". Then: "Add a third game first person asteroids." Decided with the user (2026-10-31): the 2-player aliens game is pure Space Invaders (`invaders`); Asteroids is its own game (`asteroids`); one Roblox experience with the portal as start place, replacing pickman's lobby; every board shows revives used; one free game per hour per game. |  |  |  |
| f0211:P2: The approved design is `snake/.tracker/game-design.md`, section **Game design: Snake (`snake/`)** (c0183). This issue owns these parts of it, as they are said there: **Arena and view** (the grid, its border and its size for N players), **Movement** (speed, the turns and their buffer; not Boost, not the keys), **Food** (apples), **Maps** (not "Shared arena"), and **Death, lives and revives** (death, lives and respawn; not the revive offer). The rest of it belongs to other issues (c0190's ownership table), listed under Non-goals. |  |  |  |
| f0211:P3: What should happen: |  |  |  |
| f0211:P4: The Snake rules in pure Logic: the grid arena sized from the player count, movement with two buffered turns, apples and growth, death on walls, borders and bodies (heads meeting kill both), lives and respawn. |  |  |  |
| f0211:P5: **Maps**: map 1 is empty and **map k has k−1 straight walls**, horizontal or vertical, that **never connect** (one empty tile all round, diagonals included); reaching the goal length ends the map and the next one starts. |  |  |  |
| f0211:AC1: each map's arena: the side for N players, the speed and goal, k−1 straight walls 3 to max(4, side/3) long that never connect and keep off the border and the spawn areas, map 2's wall near the middle, a seeded roll that always ends and grows the arena by 2 when the walls don't fit (`acceptance/maps.spec.luau`). |  |  |  |
| f0211:AC2: movement: a new world Ready for 2 s, one tile per step at the map's speed, Left and Right relative to the heading with two buffered turns and no Back, and the same game however time is cut, real frame rates included (`acceptance/moves.spec.luau`). |  |  |  |
| f0211:AC3: apples: players + 1 on free tiles (never on a snake), +1 length at once, 10 × map points, topped up to players + 1 whenever one is eaten, none on a full board (`acceptance/food.spec.luau`). |  |  |  |
| f0211:AC4: deaths on the border, walls and bodies (its own included, a leaving tail excepted), heads meeting kill both, a Ready snake solid, 3 lives, the 1.5 s wait, the respawn at the safest tile with 4 segments and a 2 s Ready, and dying and out bodies off the board (`acceptance/deaths.spec.luau`). |  |  |  |
| f0211:AC5: the goal length 10 + 2k clears the map: a 2 s MAP CLEAR, 100 × k, then the next map with one more wall, every snake with lives back to 4 segments at its spawn, score and lives kept, and its speed (`acceptance/progress.spec.luau`). |  |  |  |
| f0211:AC6: the rules played end to end: a bot clears maps 1 to 4, and a four-snake game keeps the board consistent (`acceptance/play.spec.luau`). |  |  |  |
| f0211:AC7: None: every rule is a number or a position a spec checks. |  |  |  |
| f0211:AC8: None in this issue: it has no adapter. How the rules look and feel (the minimap, the eased turn, MAP CLEAR and Ready) is f0213's Observed. |  |  |  |

## Source files

| file | claims |
|---|---|
| snake/src/shared/Logic/Maps/init.luau |  |
| snake/src/shared/Logic/World/init.luau |  |
