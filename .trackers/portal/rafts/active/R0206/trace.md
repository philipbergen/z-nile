# Trace: R0206

Commit: 8d69f844c841e6b2d6d018ecb996ce5954237076

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0207:P1: The user, 2026-10-31: "I want to branch out into multiple games, they will each have their own directory in the project: first person snake, first person asteroids. I also want a new project for a landing portal where you can scroll between the games and see the highscores for each, the same cost model remains but it shoudl show 5 robux for each game witha slash through showing it is currently on sale for 1 robux. highscores shoudl show how many revives were used. I want you to design a full fun playable game for both of those two new game ideas. I also want both snake and asteroids to be a two player game, snakes can even be n-player up to a high number just make the wold bigger. Snakes should have maps that once you have reached a certain length the game ends and we move to a new map, the first is empty, then one wall somewhere in the middle, then two, then three and so on. The walls can be vertical and horizontal but do not connect. for asteroids we could have a two player version where each player is attacking the aliens from opposing sides. You can shoot each other's barriers. the aliens would then come in from the side and and split into two groups that move toward either player". Then: "Add a third game first person asteroids." Decided with the user (2026-10-31): the 2-player aliens game is pure Space Invaders (`invaders`); Asteroids is its own game (`asteroids`); one Roblox experience with the portal as start place, replacing pickman's lobby; every board shows revives used; one free game per hour per game. |  |  |  |
| f0207:P2: The approved design is `portal/.tracker/game-design.md`, section **Design: Portal (`portal/`)** (c0183). This issue owns these parts of it, as they are said there: from "Each card shows", "FREE GAME READY" and "Next free game in mm:ss". The rest of it belongs to other issues (c0190's ownership table), listed under Non-goals. |  |  |  |
| f0207:P3: What should happen: |  |  |  |
| f0207:P4: Each card counts down to that game's next free game, per player ("Next free game in mm:ss"), and flips to FREE GAME READY when it is due. |  |  |  |
| f0207:AC1: Pure `Logic/Card` timer rules: `Card.countdown`, `Card.remaining`, `Card.at`, `Card.due`, `Card.badge` (sale + timer stacked, `words.nextFree` optional fallback), `Card.states` and `Card.parse` `wait` validation, `Card.answer` `nextFree` lifecycle, `Card.BADGE_SPLIT`, and `>= Card.MIN_TEXT` (12 px) readability on every screen. |  |  |  |
| f0207:AC2: Server adapter `Cards.luau` on a stub server: sends per-player relative `wait` seconds from `PaidPlay.status(record, os.time()).nextFree`, recomputes `wait` as `os.time()` advances across sends, flips to `free = true` at `nextFree`, preserves `nextFree` on first `busy`, clears `wait` on `down`/second `busy`/free/unpublished, and isolates players. |  |  |  |
| f0207:AC3: Client adapter `CarouselView.luau` on a stub client: renders `"Next free game in mm:ss"` in `Badge.Timer` with `Badge` split at `Card.BADGE_SPLIT` (restoring full height when hidden), ticks independently per card on `RenderStepped` via monotonic `os.clock()`, flips straight from `00:01` to `"FREE GAME READY"` at zero, re-asks `Remotes.Cards` once (coalesced) per expiry, and resets anchor/guard on a fresh server answer. |  |  |  |
| f0207:AC4: `Card` has unit specs covering the timer rules; `Logic` stays engine-free and every dependency is declared (`tests/meta/architecture.spec.luau`). |  |  |  |
| f0207:AC5: None. |  |  |  |
| f0207:AC6: OC1: In Studio playtest of `portal`, play one game (consuming its free start), return to the portal, and confirm that card shows `"5 R$"` struck through, `"1 R$ SALE"`, and `"Next free game in 59:xx"` counting down smoothly once per second while the other games still show `"FREE GAME READY"`. |  |  |  |

## Source files

| file | claims |
|---|---|
| portal/src/client/CarouselView.luau |  |
| portal/src/server/Cards.luau |  |
| portal/src/shared/Logic/Card/init.luau |  |
