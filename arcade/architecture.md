# Arcade architecture

The shared library's design, from the plan the user approved on 2026-10-31 (captured in c0183). Every design that uses the library must agree with it; changing it is a design decision, made in z-design.

## Context
Pickman (first-person Pac-Man) is the only game in the repository today. The user wants it to become one game in an arcade:
- three new games, each its own project and directory: **first-person Snake**, **first-person Space Invaders** (the 2-player design first asked for as "asteroids"; project `invaders`), and **first-person Asteroids** (added by the user after the first draft; project `asteroids`);
- a new **portal** project: the landing place where you scroll between the games and see each game's hiscores;
- Snake is N-player (up to a high number, with a bigger world) and Invaders is 2-player;
- the cost model stays (f0145: one free game per hour, then 1 Robux per game, a revive for 1 Robux, playtests never charge), but each game is shown as **5 R$, struck through, on sale for 1 R$**, and every hiscore row shows **how many revives the run used**.

Decisions taken with the user (2026-10-31):
| Topic | Decision |
|---|---|
| Invaders | Pure Space Invaders (no splitting rocks). Project `invaders/`. |
| Asteroids | A third new game: first-person Asteroids. Project `asteroids/`. It is 2-player too, because the original request asked for 2-player asteroids. |
| Experience | One Roblox experience. The portal is the start place and replaces Pickman's lobby place, which retires. Pickman, Snake, Invaders and Asteroids are places in it. (superseded 2026-12-08: one shared game place, f0550) |
| Revives | Every board, Pickman's included, shows revives used. Pickman's f0145 "lives spent" becomes revives (captured as a scope change to f0145, which another session is preparing; f0145 itself is not edited here). |
| Free game | One free game per hour **per game** per player. |

This repo only takes work through its tracker (AGENTS.md: no code without an issue, every change in a worktree under `.worktree/`, landed by PR or `./zn land`). So this plan's **output is the tracker work**: the game designs below become each project's `game-design.md`, and the work becomes captured issues. Implementation then goes through z-design → z-raft → z-ready → z-code as usual.

## Technical skeleton

**A fourth new project: `arcade/`, a shared library.** It holds the code that every place uses. It is its own project with its own gate, specs and `arcade-arch` rules.
- `arcade/src/shared/Logic/<Feature>` maps to `ReplicatedStorage.Arcade`. `arcade/src/server` maps to `ServerStorage.Arcade`, which never replicates, so receipts and DataStore code stay off clients.
- Each place's `*.project.json` maps both with `"$path": "../arcade/..."`.
- Adapters require `@game/ReplicatedStorage/Arcade/...` (and `@game/ServerStorage/Arcade/...` from server roots). `graph.srcAliasAllowed` in `z-nile/lib/graph.luau` must allow that.
- **Game Logic never requires arcade Logic.** Arcade features are leaves that adapters wire in, and game Logic gets them as parameters (an RNG, a store, a travel status). That keeps pickman-arch rules 2 and 5. Lune tests reach arcade through an `@arcade` alias in each home's `.luaurc`.
- **What moves into arcade, in order:**
  1. Hiscores: per-game store names (Pickman keeps today's names), a `revives` field on rows, one generic `Boards` server adapter. (f0197: `Logic/Hiscores` names a title's stores from its prefix, `Hiscores.names(prefix)`, where Pickman's prefix `""` gives today's `Hiscores`, `HiscoreEntries` and `HiscoreTop`; the progress figure keeps its stored name `level` for every title; `src/server/Boards.luau` is opened per title with `Boards.open(prefix)`; `src/shared/HiscoreGames.luau` lists every title's prefix and the name of its progress figure.)
  2. Travel.
  3. PaidPlay: the per-game free hour as an atomic UpdateAsync, purchase decisions, an idempotent receipt ledger, and a `Receipts` adapter that every place installs.
  4. Rng.
  5. The Pad and Touch cores (generic folds only; each game keeps its key map).
  6. First-person Look.
  - The Session clock and intent limiter move only when Snake needs them.
- **Pickman migrates one feature at a time:** an arcade issue copies the feature and its specs, then a pickman issue switches the adapters and deletes the old copy. A raft never spans two projects (one exception: f0550, a portal ticket that adds GameTable, Hosted and Host, decided with the owner 2026-12-08).
- **Gate and selector, all in z-nile:**
  - `graph.affectedSpecs` re-runs a home's place specs when anything under any `$path` of its project files changes, another home's folders included (c0185; the old rule named `src/` and `lobby.project.json`).
  - `z-nile/affected.luau` matches every `*.project.json`.
  - `pickman/tests/lib/place.luau` moves into the shared harness and reads its script roots from the project file.
  - `tests/meta/architecture.spec` fails any Logic require that resolves outside its home.
- **Hard-coded pickman paths to generalize:**
  - `scripts/hooks/stop.sh:16`
  - `z-nile/tests/lib/cachepaths.luau:18`
  - the root `.luaurc`'s `logic` and `shared` aliases
  - `.github/workflows/deploy.yml` paths-ignore (otherwise every new tracker push triggers a deploy)

**Places and publishing.**
- One manifest, `portal/experience.json` (c0210), lists the experience's two places: its env vars, the build it publishes (a project file, its runtime scripts' folder, any extra id attributes) and its version's name; `portal/scripts/lib/experience.luau` is its one reader and `portal/scripts/lib/beta.luau` the plan. A place whose env var is unset is not published.
  - `ROBLOX_BETA_PLACE_ID` is the portal (start place); until f0209 it publishes pickman's lobby.
  - The shared game place uses `ROBLOX_BETA_GAME_PLACE_ID` (its name kept; `…_GAMES_…` is accepted too) and publishes `portal/games.project.json`. The per-game variables (`…_PICKMAN_…`, `…_SNAKE_…`, `…_INVADERS_…`, `…_ASTEROIDS_…`) are superseded (f0550): no place reads them.
  - The publisher writes `GamesHosted` (arcade's `Hosted`) beside the place ids: each game of the game table whose place is published and whose two entries that place's project mounts.
- Every place gets the experience's place ids as `ServerScriptService` attributes: `PortalPlaceId` and `GamesPlaceId` (0 means not published; superseded per-game attributes `PickmanPlaceId`, `SnakePlaceId`, `InvadersPlaceId`, `AsteroidsPlaceId` are no longer read). `src/shared/GameTable.luau` is the one table that maps every game to its place and mode caps. `LobbyPlaceId` becomes `PortalPlaceId`.
  - The attributes are on `ServerScriptService` (where `Beta.project` writes them today), so they stay on the server. A place reads them with arcade's `Places.read(read)` (`src/shared/Places.luau`, a config module outside Logic, so the Travel feature names no game), its adapter passing `ServerScriptService:GetAttribute`; the names are `Places.attribute(name)` for each of `Places.NAMES` (f0199).
- The deploy scripts and the runtime-test runner (`--place <name>`) live in `portal/scripts/` (c0210). f0169 (live publish) builds on that.

**Unknowns that prep must settle with experiments:**
- **E1:** whether `rojo build`, `rojo serve`, `rojo sourcemap` and `luau-lsp` accept a `$path` outside the home.
- **E2:** cross-root requires in Roblox (expected not to work, hence the wiring rule above).
- **E3:** the DataStore budget for the portal reading 4 games × 3 boards. The fallback is a cached top-10 snapshot per board. **Settled by f0206** (design, 2026-11-15): the fallback is the design. Each portal server holds a snapshot of every board it has read (each title's three boards, read by the arcade's `Boards.serve` on a relay only the server can reach) and answers from it; an ask reads a board again only `REFRESH` (30 s) after that board's last read, under the portal's read allowance (the larger of 1.5 reads a minute per player in the server and 4 a minute, 12 at once: one per board, for a first visit) and only while the engine's request budget (`StandardRead`, `OrderedList`) holds a reserve for the wallet and the purchases above the read's most. A read is at most two `GetSortedAsync` (the arcade tries a rejected page size once more) and twelve `GetAsync`, and is charged so against the live budget; each read takes one token of the allowance, so in the usual case (one page try) the portal stays under the per-server sorted-read budget (5 + 2 per player a minute) whatever its clients ask, and the live budget check refuses a read the engine cannot cover. Across the experience (300 + 2 per concurrent user a minute) the portal spends 1.5 a minute per portal player, with at most 4 a minute for a server of one or two players and 12 once at each server's start. What `GetRequestBudgetForRequestType` reports on a fresh live server is not proven here (f0206 E8, an Observed step): if it starts below the reserve, the first boards wait for it. Proven on the real `Boards` by f0206's `budget.spec`.
- **E4:** ProcessReceipt retried in another place. Every place installs the same idempotent handler, with one play product per game or a pending-intent record.
- **E5:** a party teleport into a reserved server for 2-player Invaders. This can only be tested on Beta.
- **E6:** a Lune benchmark of a 24-player Snake arena (step cost and snapshot bytes) to set the player cap.
- **E7:** drawing the Asteroids wrap-around in first person: the cost of rendering the tiled field (nearby copies only) and whether it reads clearly in a Studio prototype.

## Features

### PaidPlay and Receipts (f0201)
The cost model every game shares (f0145's, per game: one free start per rolling hour per game, then 1 R$ a play, a revive for 1 R$, playtests never charge).
- `src/shared/Logic/PaidPlay` (a leaf: it requires nothing): the record of one player in one game (`free`, `plays`, `revives`, the last 50 receipt ids), the free-hour claim, the receipt ledger, the mode (`live`, `test`, `closed`) and the catalog's product map. It never names a game: a game is a catalog entry passed in.
- `src/server/Catalog.luau`: one entry per game (its name, title, its two stores, the attribute names of its two product ids). A new game is one entry and two Developer Products; no code changes.
- `src/server/Wallet.luau`: a player's records (stored in f0145's shape) through one `UpdateAsync` per decision (the arrival's claim, a revive used, a refund, a grant), the portal's passes (MemoryStore, only after a failed read), the run's revive count, and the guards, per player and game, that bound what one client can make it spend.
- `src/server/Receipts.luau`: installed by **every place** (E4): `ProcessReceipt` for every game's products (a receipt grants into the product's own game record by user id, wherever it is processed), the purchase prompts, and the test purchase screen's server side. The first `Receipts.start` installs once (and returns `true`), and each later call adds its `granted` and `closed` handlers (and returns `false`, ignoring duplicates of the same function), so every caller filters for its own titles and kinds (`c0569`).
- `src/shared/Prices.luau`: the badge text ("5 R$" struck through, "1 R$", "SALE") and a revive's price ("1 R$", nothing struck; f0395), the one config table the portal and the screens print.
- `src/shared/TestPurchase.luau`: the test purchase screen, a client adapter module every place's client boots. It is the one client adapter in the library: it wires nothing into a game's screen, it stands in for Roblox's own purchase dialog in test mode. A place's own handlers of Return, KeypadEnter, ButtonA, Backspace, ButtonB and taps act through ContextActionService bindings below priority 3000, or skip processed input, or check `TestPurchase.isOpen()`; a device tracker is exempt. Its lines are rich text: a play's price line strikes the badge's struck price (f0395).
- Roblox's `ServerScriptService` attributes set by the publisher: `PaidPlay` (`"live"` for live mode) and each catalog entry's two product ids.

### Travel and Places (f0199)
- `src/shared/Logic/Travel` (the leaf, the copied rules): pickman's Travel, byte for byte (the teleport request, its timeout, cool-down and place-id check), so every place teleports by the same rules. Until c0200 switches pickman and deletes its copy, a change to either copy is made to both.
- `src/shared/Places.luau` (the place list and the attribute read, the one place in the library that names the experience's places; `src/server/Catalog.luau` names the games' paid-play entries): `Places.read(read)` reads `PortalPlaceId` and `GamesPlaceId` (superseded: `PickmanPlaceId`, `SnakePlaceId`, `InvadersPlaceId` and `AsteroidsPlaceId`) through the read a place's adapter passes in, each value through `Travel.destination`; a place that is not published is absent from the answer, and `Places.game(ids, name)` looks up the game's place through `src/shared/GameTable.luau`.

### The shared game place (f0550)
Every game runs in one shared game place (`portal/games.project.json`). The portal never sends a player to a public server of it: every play goes into a reserved server (from a pool for solo/arena, or a fresh id for a pair), writes a server-only record `{ title, mode, cap }` under that server's id in the MemoryStore hash map `ArcadeServers`, and only then teleports. TeleportData is never trusted.
- `src/shared/GameTable.luau` (outside Logic, requires nothing): the one table that maps every game to its place (`Games`) and server mode caps.
- `src/shared/Hosted.luau` (outside Logic, requires only `GameTable`): computes which games `portal/games.project.json` mounts under both `ServerStorage.Games` and `ReplicatedStorage.Games`, encodes/parses the portal's `GamesHosted` attribute on `ServerScriptService`, and holds the player-facing refusal texts.
- `src/shared/Logic/Host` (a pure leaf): record validation against the hosted lineup, arrival queueing while reading and starting, admission up to the cap, and permanent refusal on missing/unusable records or failed/timed-out starts.
- `src/server/Host.luau` (server-only adapter): reads the record at boot by `game.PrivateServerId` from `ArcadeServers`, sets `ReplicatedStorage`'s `ArcadeGame` attribute, starts the game once, marks admitted players with `ArcadeAdmitted`, and sends refused players back to the portal (or kicks them).
- **Contract to join the shared place**: mount the game's server entry at `ServerStorage.Games.<name>` and client entry at `ReplicatedStorage.Games.<name>` with one loader entry in each `Main`; its server `start(context)` returns promptly (within `START_SECONDS`) and admits nobody itself, checking `context.admitted` and listening via `context.onAdmit`.

## Input and look cores (f0203)
Four leaf features in `src/shared/Logic/`, with no dependency on each other or on any game: **Rng** (a seeded Park-Miller generator; the generator is plain data, a `Stream` of multiplier, mix and offset picks its sequence, and `Rng.draw` hands game Logic a `(n) -> number` it can take as a parameter without requiring arcade), **Pad** (the gamepad's generic folds: the stick's sector fold with hysteresis in tilt and angle, `"both"` or `"horizontal"` axes, the look stick's rate in radians, and the driving controller), **Touch** (a fold over finger events into named-button presses and releases, swipes and look steps, with each screen half used for swipes, looking or nothing) and **Look** (free look, the arrows' look and spring-back, the eased turn, and snapshot blending, in radians: yaw positive left, pitch positive up). Each takes its tuning as a parameter (`Pad.tune`, `Look.tune`; the defaults are pickman's accepted values, f0146 and f0104).
- **Every game builds its input from these cores**, and every action it has gets a key, a gamepad input and a touch control (pickman's rule, f0146). The cores hold no key map: each game's adapters keep their own (the key names, the button names, which touch buttons exist and where), and map the cores' directions (`"up" | "down" | "left" | "right"`) and button names onto the game's own intents. A touch button's hit area is its rectangle: a round control (Invaders' FIRE disc) is drawn inside a square of at least `Touch.MIN_TARGET` a side.
- Game Logic never requires them (Technical skeleton): an adapter folds the input and sends intents, and a game's Logic that needs randomness takes an `Rng.draw` function, or keeps its own state and is passed a draw.
- **Open per game**: the games' designs name no input for snake's look on a gamepad and on touch (f0213), and for asteroids' look on touch (f0222). Those issues decide them; the cores serve either way (`Pad.look` into `Look.turn`, a `"look"` half into `Look.mouse`).
- **Differences from pickman's copies (c0204)**, for c0204 to keep or change knowingly:
  - Rng: a seed that is not finite counts as 0 (pickman's ghost generator carried the NaN); the seed is reduced before it is mixed, so above about 1.29e11 the Picks stream is exact where pickman's rounds; `int` refuses an `n` below 1 or not whole (pickman's gave NaN); pickman's three streams are `{16807, 1, 0}`, `{48271, 69621, 7}` and `{16807, 48271, 11}`.
  - Pad: `look` returns radians (pickman's returns mouse pixels for `View.look`; the same to rounding); the `"horizontal"` axes are new; a resting stick turns nothing even with no dead zone; the button map stays pickman's.
  - Touch: buttons are named and send a press on begin and a release on end (pickman's send one effect on begin, so c0204 maps the press); a begin or move at a point that is not finite is dropped (pickman's classifies such a begin as the look zone and sends a NaN look step); a swipe returns a direction (pickman's returns its turn intent); the HUD layout (`blocks`, `snapRect`, `hopRect`, `fireRect`, `pickRect`, `buttons`) stays pickman's.
  - Look: radians and a tuning instead of View's constants; a mouse step or turn that is not finite changes nothing (pickman's `View.look` carries the NaN); `ease` and `spring` ignore a `dt` that is not a positive finite number (pickman's `Camera` hands any `dt` to `approachYaw`); `alpha` is clamped (pickman clamps in `interpolate`); `aim`, `headingYaw` and the maze-shaped helpers stay pickman's.

## Allowed dependencies

One `Consumer -> Provider` per line.

```deps
# PaidPlay, Travel and Host are leaves
```
