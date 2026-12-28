# Trace: R0567

Commit: ba3c04b2fa0245b58205f01c5e1421a50a483283

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0212:P1: The user, 2026-10-31: "I want to branch out into multiple games, they will each have their own directory in the project: first person snake, first person asteroids. I also want a new project for a landing portal where you can scroll between the games and see the highscores for each, the same cost model remains but it shoudl show 5 robux for each game witha slash through showing it is currently on sale for 1 robux. highscores shoudl show how many revives were used. I want you to design a full fun playable game for both of those two new game ideas. I also want both snake and asteroids to be a two player game, snakes can even be n-player up to a high number just make the wold bigger. Snakes should have maps that once you have reached a certain length the game ends and we move to a new map, the first is empty, then one wall somewhere in the middle, then two, then three and so on. The walls can be vertical and horizontal but do not connect. for asteroids we could have a two player version where each player is attacking the aliens from opposing sides. You can shoot each other's barriers. the aliens would then come in from the side and and split into two groups that move toward either player". Then: "Add a third game first person asteroids." Decided with the user (2026-10-31): the 2-player aliens game is pure Space Invaders (`invaders`); Asteroids is its own game (`asteroids`); one Roblox experience with the portal as start place, replacing pickman's lobby; every board shows revives used; one free game per hour per game. |  |  |  |
| f0212:P2: The approved design is `snake/.tracker/game-design.md`, section **Game design: Snake (`snake/`)** (c0183). This issue owns these parts of it, as they are said there: **Maps** ("Shared arena", with its banner naming the winner) and **Players** ("Arena", and the HUD's top 3 of lengths in the arena); in `arcade/.tracker/architecture.md`, **Unknowns** E6 and the Session clock and intent limiter. The rest of it belongs to other issues (c0190's ownership table), listed under Non-goals. |  |  |  |
| f0212:P3: What should happen: |  |  |  |
| f0212:P4: **N players** (up to a tuning cap, 24 to start) share one arena whose size grows with the player count; the first to the goal length wins the map and everyone moves on together; joining mid-map spawns at the safest tile. |  |  |  |
| f0212:P5: The arena's server session in the Snake place (f0213), and a player arriving from the portal's ARENA button joins it. |  |  |  |
| f0212:P6: What only an arena shows, in f0213's view: the banner naming the map's winner, and the HUD's top 3 of lengths. |  |  |  |
| f0212:P7: A load experiment (E6) sets the cap: step cost and snapshot bytes per tick. |  |  |  |
| f0212:P8: If the arena needs pickman's Session clock or intent limiter, they move into arcade first ("The Session clock and intent limiter move only when Snake needs them"), by an arcade issue and a pickman switch chore that f0212's prep captures and f0212 then depends on (a raft never spans two projects). |  |  |  |
| f0212:AC1: Shared arena enforces `CAP = 24`, sets `w.shared = true` even with 1 player, spawns mid-map joiners at `World.safest` with 2 s Ready without resizing the active map, frees departed seats without shifting indices, compacts and resizes on map transitions with spread-out spawns, and resets to idle when empty (`acceptance/arena.spec.luau`). |  |  |  |
| f0212:AC2: Map winner receives `250 × k` total bonus (deterministic tie-break on simultaneous clear), banner displays `"{name} WINS MAP {k}!"` through `MAP CLEAR` (even if winner disconnects) and clears on next map, and `top3` ranks active lengths descending (`acceptance/winner.spec.luau`). |  |  |  |
| f0212:AC3: Per-player intent validation and rate limiting (`0.02 s` gap, unthrottled boost release), `dt` clamping (`0.1 s`), and compact flat-packed snapshots capped at `10 Hz` staying `<= 2048 B` steady JSON for 24 players (`acceptance/replication.spec.luau`). |  |  |  |
| f0212:AC4: Option 1 shared-place `ServerStorage.Games.snake.ArenaSession` integrates with `f0550`'s `Host` context, `Wallet.arrive`, `ReplicatedStorage.Snake.Remotes`, and `PlayerRemoving`; `server/init.luau` routes `mode == "arena"` via `@self/ArenaSession`; `ReplicatedStorage.Games.snake.ArenaHud` renders `WinnerBanner` and `Top3` rows (`acceptance/adapters.spec.luau`). |  |  |  |
| f0212:AC5: None. |  |  |  |
| f0212:AC6: OC1: In a published Beta/Studio shared game place with 2+ clients joining Snake ARENA from the portal, confirm both appear in the same arena, mid-map joiner spawns safely after Ready, the winner banner names the winner on map clear, and the top-3 list stays readable during play. |  |  |  |
| f0215:P1: The user, 2026-10-31: "I want to branch out into multiple games, they will each have their own directory in the project: first person snake, first person asteroids. I also want a new project for a landing portal where you can scroll between the games and see the highscores for each, the same cost model remains but it shoudl show 5 robux for each game witha slash through showing it is currently on sale for 1 robux. highscores shoudl show how many revives were used. I want you to design a full fun playable game for both of those two new game ideas. I also want both snake and asteroids to be a two player game, snakes can even be n-player up to a high number just make the wold bigger. Snakes should have maps that once you have reached a certain length the game ends and we move to a new map, the first is empty, then one wall somewhere in the middle, then two, then three and so on. The walls can be vertical and horizontal but do not connect. for asteroids we could have a two player version where each player is attacking the aliens from opposing sides. You can shoot each other's barriers. the aliens would then come in from the side and and split into two groups that move toward either player". Then: "Add a third game first person asteroids." Decided with the user (2026-10-31): the 2-player aliens game is pure Space Invaders (`invaders`); Asteroids is its own game (`asteroids`); one Roblox experience with the portal as start place, replacing pickman's lobby; every board shows revives used; one free game per hour per game. |  |  |  |
| f0215:P2: The approved design is `snake/.tracker/game-design.md`, section **Game design: Snake (`snake/`)** (c0183). This issue owns these parts of it, as they are said there: **Death, lives and revives** (the game over and the revive offer) and **Players** ("Every run, solo or arena, goes to Snake's boards"). The rest of it belongs to other issues (c0190's ownership table), listed under Non-goals. |  |  |  |
| f0215:P3: What should happen: |  |  |  |
| f0215:P4: Snake's runs go to Snake's boards (score, map, revives); game over offers the 1 R$ revive (3 lives, keeping score and map; 10 s in an arena while play goes on); game over returns to the portal. |  |  |  |
| f0215:AC1: `World.revive` restores 3 lives keeping score and map, places via `World.safest` (clearing crumbs/golden without scoring), and defers cleanly on full boards and `MAP CLEAR` (`acceptance/revive.spec.luau`). |  |  |  |
| f0215:AC2: `World.Offer` runs the 10 s solo/arena revive offer, holds/caps live receipt await at 30 s, tracks revives/refunds, closes on leave, suppresses on refuse, and formats overlay text (`acceptance/offer.spec.luau`). |  |  |  |
| f0215:AC3: `Submits`, `Revives`, `Returns`, `OfferView`, and `ReturnView` wire arcade `Boards`, `Wallet`, `Receipts`, `TestPurchase`, `Places`, and `Travel` (`acceptance/adapters.spec.luau`). |  |  |  |
| f0215:AC4: Snake architecture rules hold (`--!strict`, pure Logic, no outside-home Logic requires, unit specs) (`tests/meta/architecture.spec.luau`). |  |  |  |
| f0215:AC5: None: every behavioural rule is deterministic and covered by Checked criteria. |  |  |  |
| f0215:AC6: OC1: In a Studio playtest of Snake (solo and shared arena), verify losing all 3 lives shows `REVIVE?` with `1 R$`, `REVIVE` and `END GAME` buttons work (and test purchase dialog intercepts `Return`/`Backspace` without double-firing), declining/timing out shows `GAME OVER`, `REVIVES <n>`, rank/miss line, and `TAP TO RETURN TO THE PORTAL`, and in a shared arena other snakes continue playing during the 10 s offer. |  |  |  |

## Source files

| file | claims |
|---|---|
| snake/src/client/ArenaHud.luau |  |
| snake/src/client/OfferView.luau |  |
| snake/src/client/ReturnView.luau |  |
| snake/src/client/init.luau |  |
| snake/src/server/ArenaSession.luau |  |
| snake/src/server/Returns.luau |  |
| snake/src/server/Revives.luau |  |
| snake/src/server/Sessions.luau |  |
| snake/src/server/Submits.luau |  |
| snake/src/server/init.luau |  |
| snake/src/shared/Logic/Arena/init.luau |  |
| snake/src/shared/Logic/World/Offer.luau |  |
| snake/src/shared/Logic/World/init.luau |  |
