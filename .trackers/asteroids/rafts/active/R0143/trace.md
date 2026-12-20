# Trace: R0143

Commit: 0fc7f63339839332c3d3caaed9f0ba0f9a9e74b8

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0220:P1: The user, 2026-10-31: "I want to branch out into multiple games, they will each have their own directory in the project: first person snake, first person asteroids. I also want a new project for a landing portal where you can scroll between the games and see the highscores for each, the same cost model remains but it shoudl show 5 robux for each game witha slash through showing it is currently on sale for 1 robux. highscores shoudl show how many revives were used. I want you to design a full fun playable game for both of those two new game ideas. I also want both snake and asteroids to be a two player game, snakes can even be n-player up to a high number just make the wold bigger. Snakes should have maps that once you have reached a certain length the game ends and we move to a new map, the first is empty, then one wall somewhere in the middle, then two, then three and so on. The walls can be vertical and horizontal but do not connect. for asteroids we could have a two player version where each player is attacking the aliens from opposing sides. You can shoot each other's barriers. the aliens would then come in from the side and and split into two groups that move toward either player". Then: "Add a third game first person asteroids." Decided with the user (2026-10-31): the 2-player aliens game is pure Space Invaders (`invaders`); Asteroids is its own game (`asteroids`); one Roblox experience with the portal as start place, replacing pickman's lobby; every board shows revives used; one free game per hour per game. |  |  |  |
| f0220:P2: The approved design is `asteroids/.tracker/game-design.md`, section **Game design: Asteroids (`asteroids/`)** (c0183). This issue owns these parts of it, as they are said there: **The field and view** ("The rules are 2-D") and **Rules (the classic)** (not the revive offer). The rest of it belongs to other issues (c0190's ownership table), listed under Non-goals. |  |  |  |
| f0220:P3: What should happen: |  |  |  |
| f0220:P4: Solo Asteroids in pure Logic: the wrap-around field, the ship's turn, thrust and drag, up to four shots, rocks that split large → medium → small, both saucers, hyperspace with its risk, lives with an extra every 10,000, and the waves. |  |  |  |
| f0220:AC1: a 1,024 x 768 wrap-around field: every body wraps, distances run the short way across the wrap, and a move is checked along its whole length. |  |  |  |
| f0220:AC2: the ship turns 3 headings a tick, thrusts 0.1 along its new heading with inertia, loses 1% a tick to drag and never passes 6 a tick. |  |  |  |
| f0220:AC3: up to 4 shots from the nose at 8 a tick plus the ship's velocity, each flying 60 ticks and wrapping, hitting the nearest target along its move. |  |  |  |
| f0220:AC4: rocks split large into 2 medium into 2 small, scoring 20, 50 and 100; ramming one costs a life and the rock still splits and scores. |  |  |  |
| f0220:AC5: the large saucer (200) fires at random, the small (1,000) aims at the ship, closer as the score rises, and comes more often in later waves; both cross edge to edge. |  |  |  |
| f0220:AC6: hyperspace puts the ship at a random spot for 30 ticks, and it explodes on re-entry 1 time in 6. |  |  |  |
| f0220:AC7: 3 lives and one more every 10,000; a lost ship comes back at the centre once it is clear, protected 120 ticks; the last life lost is game over. |  |  |  |
| f0220:AC8: wave 1 has 4 large rocks and each later wave 2 more, up to 11, on the edges clear of the ship; the next wave starts 120 ticks after the last rock. |  |  |  |
| f0220:AC9: a seeded, deterministic, JSON-safe run at 60 ticks a second, whose events carry their kinds' fields. |  |  |  |
| f0220:AC10: every Logic feature is engine-free, requires only declared edges and has unit specs. (The meta spec checks the features that exist; AC1 to AC9's `@logic/<Feature>` requires are what prove the six exist, `Pilot` through `Classic`'s require of it.) |  |  |  |
| f0220:AC11: None: every rule is a number or an order a spec checks. |  |  |  |
| f0220:AC12: None in this issue: it has no view. How the rules feel from the cockpit (the turn rate, the drag, the saucers' pace) is f0222's Observed criteria, and each is one number in a table. |  |  |  |
| f0221:P1: The user, 2026-10-31: "I want to branch out into multiple games, they will each have their own directory in the project: first person snake, first person asteroids. I also want a new project for a landing portal where you can scroll between the games and see the highscores for each, the same cost model remains but it shoudl show 5 robux for each game witha slash through showing it is currently on sale for 1 robux. highscores shoudl show how many revives were used. I want you to design a full fun playable game for both of those two new game ideas. I also want both snake and asteroids to be a two player game, snakes can even be n-player up to a high number just make the wold bigger. Snakes should have maps that once you have reached a certain length the game ends and we move to a new map, the first is empty, then one wall somewhere in the middle, then two, then three and so on. The walls can be vertical and horizontal but do not connect. for asteroids we could have a two player version where each player is attacking the aliens from opposing sides. You can shoot each other's barriers. the aliens would then come in from the side and and split into two groups that move toward either player". Then: "Add a third game first person asteroids." Decided with the user (2026-10-31): the 2-player aliens game is pure Space Invaders (`invaders`); Asteroids is its own game (`asteroids`); one Roblox experience with the portal as start place, replacing pickman's lobby; every board shows revives used; one free game per hour per game. |  |  |  |
| f0221:P2: The approved design is `asteroids/.tracker/game-design.md`, section **Game design: Asteroids (`asteroids/`)** (c0183). This issue owns these parts of it, as they are said there: **2 players**, as rules (not "Pairing"). The rest of it belongs to other issues (c0190's ownership table), listed under Non-goals. |  |  |  |
| f0221:P3: What should happen: |  |  |  |
| f0221:P4: Two ships share one field from opposite sides with 1.5 × the rocks; own scores, lives and revives; no friendly fire by default, ships bounce; a lone survivor plays on. |  |  |  |
| f0221:P5: Pure Logic: the place that runs it, and the party's arrival, are f0222's. |  |  |  |
| f0221:AC1: two ships share one field from opposite sides, with the solo waves at 1.5 x the rocks, clear of both ships. |  |  |  |
| f0221:AC2: each player has their own ship, shots, score, lives and extra lives on the shared rocks; the saucer fires at the nearer ship. |  |  |  |
| f0221:AC3: by default shots pass through the other ship and the ships bounce off each other; each is one switch. |  |  |  |
| f0221:AC4: a lone survivor plays on; the match ends when both are out; each player revives on their own, or leaves. |  |  |  |
| f0221:AC5: a seeded, deterministic, JSON-safe match at 60 ticks a second whose players' events carry their slot. |  |  |  |
| f0221:AC6: the solo rules are unchanged: f0220's acceptance specs pass on the shared steps. |  |  |  |
| f0221:AC7: every Logic feature is engine-free, requires only declared edges and has unit specs. (The meta spec checks the features that exist; AC1 to AC5's `@logic/TwoPlayer` requires prove it exists.) |  |  |  |
| f0221:AC8: None: every rule is a number or an order a spec checks. |  |  |  |
| f0221:AC9: None in this issue: it has no view. How two ships on one field feel from the cockpits (the bounce, the race, the saucer's choice of target) is f0222's Observed criteria, and each is one number or one switch. |  |  |  |

## Source files

| file | claims |
|---|---|
| asteroids/src/shared/Logic/Classic/Rng.luau |  |
| asteroids/src/shared/Logic/Classic/init.luau |  |
| asteroids/src/shared/Logic/Field/init.luau |  |
| asteroids/src/shared/Logic/Pilot/init.luau |  |
| asteroids/src/shared/Logic/Rocks/init.luau |  |
| asteroids/src/shared/Logic/Saucers/init.luau |  |
| asteroids/src/shared/Logic/Ship/init.luau |  |
| asteroids/src/shared/Logic/TwoPlayer/init.luau |  |
