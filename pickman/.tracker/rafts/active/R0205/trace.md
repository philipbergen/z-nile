# Trace: R0205

Commit: 06934384232e5c51a7b6d5ea32477dee4d52af39

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0200:P1: The user, 2026-10-31: "I want to branch out into multiple games, they will each have their own directory in the project: first person snake, first person asteroids. I also want a new project for a landing portal where you can scroll between the games and see the highscores for each, the same cost model remains but it shoudl show 5 robux for each game witha slash through showing it is currently on sale for 1 robux. highscores shoudl show how many revives were used. I want you to design a full fun playable game for both of those two new game ideas. I also want both snake and asteroids to be a two player game, snakes can even be n-player up to a high number just make the wold bigger. Snakes should have maps that once you have reached a certain length the game ends and we move to a new map, the first is empty, then one wall somewhere in the middle, then two, then three and so on. The walls can be vertical and horizontal but do not connect. for asteroids we could have a two player version where each player is attacking the aliens from opposing sides. You can shoot each other's barriers. the aliens would then come in from the side and and split into two groups that move toward either player". Then: "Add a third game first person asteroids." Decided with the user (2026-10-31): the 2-player aliens game is pure Space Invaders (`invaders`); Asteroids is its own game (`asteroids`); one Roblox experience with the portal as start place, replacing pickman's lobby; every board shows revives used; one free game per hour per game. |  |  |  |
| c0200:P2: The approved design is `arcade/.tracker/architecture.md` (c0183). This issue owns these parts of it, as they are said there: **Technical skeleton**, "Pickman migrates one feature at a time", for Travel. The rest of it belongs to other issues (c0190's ownership table), listed under Non-goals. |  |  |  |
| c0200:P3: What should happen: |  |  |  |
| c0200:P4: Pickman's lobby and game place use arcade's Travel; pickman's `Logic/Travel` is deleted; no behaviour change. |  |  |  |
| c0200:AC1: No pickman-only copy of Travel remains: `src/shared/Logic/Travel` and `tests/unit/Travel` are deleted, both built places have `ReplicatedStorage.Arcade.Logic.Travel` and no `Shared.Logic.Travel`, all four adapters (`Starts`, `LobbyView`, `Continues`, `Returns`) require `@game/ReplicatedStorage/Arcade/Logic/Travel`, nothing in `src/` names `Shared/Logic/Travel` or `./Travel`, and `architecture.md` drops `Travel` and records the arcade library. |  |  |  |
| c0200:AC2: `Lobby` and `Flow` do not require `Travel` and handle every `Travel.Phase` from `@arcade/Logic/Travel` identically to before. |  |  |  |
| c0200:AC3: `fakeengine` serves `@game/ReplicatedStorage/Arcade/Logic/Travel`, rejects `@game/ReplicatedStorage/Shared/Logic/Travel`, and runs `Starts`, `LobbyView`, and `Returns` from the built places on arcade's `Travel`. |  |  |  |
| c0200:AC4: All 15 overridden promoted specs, `c0128/titles.spec.luau`, `c0128/guards.spec.luau`, `tests/unit/Lobby/layout.spec.luau`, and `tests/place/decline-during-revive.spec.luau` pass. |  |  |  |
| c0200:AC5: Logic stays engine-free, every require resolves, Logic never requires outside its home, every dependency is declared, and every feature has unit specs. |  |  |  |
| c0200:AC6: None (pure internal refactor with deterministic checks). |  |  |  |
| c0200:AC7: None (no behaviour change; `arcade/src/shared/Logic/Travel/init.luau` is byte-for-byte identical to the deleted file and both places already build `ReplicatedStorage.Arcade`). |  |  |  |
| c0342:P1: After f0147 is done, `pickman/tests/acceptance/f0125/speeds.spec.luau` still reads the config's ramp and `Levels.ghostRate` through `:: any`, still has the fallback `levels.ghostRate or levels.ghostSpeed`, and still wraps the ramp-top bound case in `if (Session.GAME_CONFIG :: any).ramp then`. |  |  |  |
| c0342:P2: Its case "the player's speed in the shipped config stays within one tile a tick on every level, frightened or not" loops to `Levels.COUNT + 1` (22 levels) while the other loops follow `levelsOf(Session.GAME_CONFIG)` (34), so its title is untrue for levels 23 to 34. |  |  |  |
| c0342:S1: `speeds.spec.luau` contains no `:: any` read of the ramp or of `Levels.ghostRate`, no `levels.ghostRate or levels.ghostSpeed`, and no `if (Session.GAME_CONFIG :: any).ramp then`; the ramp-top bound case runs unconditionally. |  |  |  |
| c0342:S2: The player case loops to `levelsOf(Session.GAME_CONFIG) + 1`, and every other case keeps its assertions unchanged or stricter. |  |  |  |
| c0342:S3: In the same change, c0177's `pickman/tests/acceptance/c0177/narrowed.spec.luau` moves its whole-file digest to the new text, and each of its text counts that the cleanup changes is updated to the new text's true count: the guard count at line 76 goes from 1 to 0, and the `set.tuning, ramp)` count at line 71 is restated against whatever spelling the cleaned file uses. |  |  |  |
| c0342:S4: The issue's Regression guard lists both `pickman/tests/acceptance/f0125/speeds.spec.luau` and `pickman/tests/acceptance/c0177/narrowed.spec.luau` as Overrides, and both specs pass after the change. |  |  |  |
| c0342:AC1: `speeds.spec.luau` has no `:: any` ramp/`Levels` casts, no `ghostRate or ghostSpeed` fallback, runs the ramp-top bound unconditionally, loops the player-speed case to `levelsOf(Session.GAME_CONFIG) + 1`, and `c0177/narrowed.spec.luau` asserts guard count `0`. |  |  |  |
| c0342:AC2: `tests/acceptance/f0125/speeds.spec.luau` passes. |  |  |  |
| c0342:AC3: `tests/acceptance/c0177/narrowed.spec.luau` passes. |  |  |  |
| c0342:AC4: None. |  |  |  |
| c0342:AC5: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| pickman/src/lobby/client/LobbyView.luau |  |
| pickman/src/lobby/server/Starts.luau |  |
| pickman/src/server/Continues.luau |  |
| pickman/src/server/Returns.luau |  |
| pickman/src/shared/Logic/Flow/init.luau |  |
| pickman/src/shared/Logic/Lobby/init.luau |  |
| pickman/src/shared/Logic/Travel/init.luau |  |
| pickman/tests/lib/fakeengine.luau |  |
