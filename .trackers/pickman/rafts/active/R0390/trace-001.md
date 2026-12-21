# Trace: R0390

Commit: af266b9e5d11f182e7bd24100b0a5669cc1f8dac

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0198:P1: The user, 2026-10-31: "I want to branch out into multiple games, they will each have their own directory in the project: first person snake, first person asteroids. I also want a new project for a landing portal where you can scroll between the games and see the highscores for each, the same cost model remains but it shoudl show 5 robux for each game witha slash through showing it is currently on sale for 1 robux. highscores shoudl show how many revives were used. I want you to design a full fun playable game for both of those two new game ideas. I also want both snake and asteroids to be a two player game, snakes can even be n-player up to a high number just make the wold bigger. Snakes should have maps that once you have reached a certain length the game ends and we move to a new map, the first is empty, then one wall somewhere in the middle, then two, then three and so on. The walls can be vertical and horizontal but do not connect. for asteroids we could have a two player version where each player is attacking the aliens from opposing sides. You can shoot each other's barriers. the aliens would then come in from the side and and split into two groups that move toward either player". Then: "Add a third game first person asteroids." Decided with the user (2026-10-31): the 2-player aliens game is pure Space Invaders (`invaders`); Asteroids is its own game (`asteroids`); one Roblox experience with the portal as start place, replacing pickman's lobby; every board shows revives used; one free game per hour per game. |  |  |  |
| c0198:P2: The approved design is `arcade/.tracker/architecture.md` (c0183). This issue owns these parts of it, as they are said there: **Technical skeleton**, "Pickman migrates one feature at a time", for Hiscores. The rest of it belongs to other issues (c0190's ownership table), listed under Non-goals. |  |  |  |
| c0198:P3: What should happen: |  |  |  |
| c0198:P4: Pickman's game place and its submit path use arcade's Hiscores and Boards; pickman's own copy is deleted. |  |  |  |
| c0198:P5: No behaviour change for players: the same boards, the same rows (plus revives once f0186 lands). |  |  |  |
| c0198:AC1: Pickman's `Logic/Hiscores`, `HiscoreStore` and `unit/Hiscores` are deleted, `architecture.md` is updated with no new `deps` edge, no file under `src/` requires the deleted modules, and both place project files map arcade. |  |  |  |
| c0198:AC2: `Submits`, `Ranks` and `lobby/server/Boards` wire arcade's `Boards.open(HiscoreGames.pickman.prefix)` (prefix `""`, keeping `Hiscores`, `HiscoreEntries` and `HiscoreTop`). |  |  |  |
| c0198:AC3: All 30 narrowed promoted specs (including `c0649/narrowed.spec.luau` and the 5 other chained digest pins) match their reviewed whole-file digests. |  |  |  |
| c0198:AC4: `tests/meta/architecture.spec.luau` and `tests/meta/fence.spec.luau` pass. |  |  |  |
| c0198:AC5: `tests/acceptance/c0128/guards.spec.luau` and `tests/acceptance/c0128/titles.spec.luau` pass on the narrowed specs. |  |  |  |
| c0198:AC6: OC1: On the next Beta playtest after deploy, open the portal/lobby boards, verify all-time/today/week show existing Pickman rows with `REVIVES n`, finish one run, and verify it lands on the boards and shows the game-over rank line. |  |  |  |

## Source files

| file | claims |
|---|---|
| pickman/src/lobby/server/Boards.luau |  |
| pickman/src/server/HiscoreStore.luau |  |
| pickman/src/server/Ranks.luau |  |
| pickman/src/server/Submits.luau |  |
| pickman/src/shared/Logic/Hiscores/init.luau |  |
