# The arcade plan: from one game to a live launch

Approved by the owner on 2026-12-08. This page is the order of the work. It records no ticket's state: the tracker does.

## How to see progress

- **The board** (`./zn board`): pick a project tab, then its theme chip. Each chip counts done, in flight, waiting for approval and not started.
- **One theme as a list**: `./zn list portal-work`, and the same for `arcade-work`, `pickman-work`, `snake-work`, `invaders-work`, `asteroids-work`.
- **One ticket**: `./zn status <id>`.
- **Milestones** are ticked on this page, in the pull request that lands the milestone's last ticket:
  - [ ] A: Beta is portal + shared game place, Pickman complete in it
  - [ ] B: Snake solo on Beta
  - [ ] C: Invaders (solo and two players) on Beta
  - [ ] D: Asteroids (solo and two players) on Beta
  - [ ] E: Snake arena on Beta
  - [ ] F: payment live
  - [ ] G: launched
- Owner rulings of 2026-12-08, recorded in f0550: all games go live together (no per-game open flag); on Beta a card is playable only if the shared place contains its game; a Studio-only setting picks the game to run; the Beta test runs before the code.
- Work marked **(new)** below has no ticket yet. Each is captured as a ticket before its phase starts, and this page then names its id.

## Context

The goal is one Roblox experience with two places: the **portal** (start place, carousel of games) and one **game place** that holds every game and runs the one the player picked. It needs high scores, payment, and multiplayer where a game's design has it.

Where we were on 2026-12-08:

- **Arcade library** (`arcade/src`): boards, paid play, wallet, receipts, travel, input cores are built.
- **Portal** (`portal/src`): carousel, price badges, boards, PLAY / ARENA / 2 PLAYERS, pairing, arena and invites are built. It still teleports to **one place per game**.
- **Pickman**: playable end to end, but still uses its old lobby, its own hiscore, travel and input copies, and returns to the lobby.
- **Snake, Invaders, Asteroids**: scaffolds on `main`. Their rules are written on unmerged branches (`R0141`, `R0144`, `R0143`). No view, input, session, scores or payment wiring.
- **Publishing**: Beta only, two places (lobby + Pickman). No live publish.
- The designs (`arcade/architecture.md:17,50-55`, `arcade/src/shared/Places.luau`, c0210) assume five places. Ticket **f0550 "Shared game place"** already captures the two-place idea, with an empty design.

Existing tickets are reused throughout; new work is marked **(new)**.

## Target design

### Two places
- **No new place is created.** Beta already has the two places from Pickman: the start place (today the lobby, `ROBLOX_BETA_PLACE_ID`) becomes the portal, and Pickman's game place (`ROBLOX_BETA_GAME_PLACE_ID`) becomes the shared game place. Both variables keep their names; the per-game variables c0210 planned are dropped.
- `Places` names shrink to `Portal` and `Games`. One editable table (the f0550 table) maps each game to its place; all four map to `Games`.
- The game place's Rojo project lives in `portal/` beside `portal/experience.json` (c0210's manifest, now two entries). It mounts the arcade library once and each game under its own name.

### How a server knows its game
- The portal never teleports to a public server of the game place. Every arrival is into a **reserved server**.
- Before teleporting, the portal reserves a server and writes a server-only record keyed by the reserved server's id: `{game, mode, cap}` (MemoryStore, same pattern as `PortalArenas`).
- At boot the game place reads the record by `game.PrivateServerId`, then starts that one game. No record, or an unreadable one: accept nobody and send arrivals back to the portal. TeleportData is never trusted.
- Server pools, generalizing `portal/src/shared/Logic/Arena`:
  - **solo**: an open server per game, shared by many solo players up to a cap (Pickman's one-maze-per-player model).
  - **pair**: a fresh server, cap 2 (Invaders, Asteroids).
  - **arena**: a shared server, cap 24 (Snake).
- The host refuses arrivals over the cap.

### Hosting four games in one place
- **Host** (new, in the arcade library): server module reads the record and requires one game's server entry; it publishes the game name as an attribute; a client dispatcher in `StarterPlayerScripts` requires that game's client entry. Each game's `Main.server.luau` / `Main.client.luau` becomes a module with a `start` function.
- **Namespacing**: each game mounts under its own name (`ReplicatedStorage.<Game>`, server and client folders likewise) instead of the shared `Shared` / `Server` / `Client`. Remotes move to a per-game folder. Each game's own `default.project.json` keeps the same paths plus a two-line bootstrap, so a game still runs alone for its tests.
- **Once per place**: `Receipts` (ProcessReceipt) and the `ArcadePaidPlay` remotes are installed by the host, not by each game.
- **Way back**: one shared return (arcade `Travel` + `PortalPlaceId`) used by every game's game-over screen.

### The contract every game meets
1. `start(context)` on server and client, nothing running at load.
2. Arrival: `Wallet.arrive(game)` consumes the play.
3. Game over: submit to `Boards.open(prefix)` with score, progress and revives; offer the 1 R$ revive; return to the portal.
4. Input through arcade `Pad`, `Touch`, `Look`.
5. Declares its modes and caps in the one game table.

## Phases

### Phase 0: decisions and documents
- Design **f0550** to the target above. Update `arcade/architecture.md`, `portal/game-design.md` and each game's design: no game owns a place.
- Owner decisions to settle (see the last section).

### Phase 1: land what is in flight
- **c0200** (Pickman on arcade travel), **f0396** (start-level picker in the portal), **f0207** (free game timer), **d0405** (wallet busy read).
- Merge the rules branches: Snake **f0211**, **f0214**; Invaders **f0216**, **f0217**; Asteroids **f0220**, **f0221**.

### Phase 2: the shared game place, with Pickman as its first game
1. Experiments first (Beta only): reserved-server record read by `PrivateServerId` (run 2026-12-08 for f0550: passed on every line, results in f0550's design); party teleport into a reserved server (E5, f0218's); Rojo mounting four homes into one place (extends E1, run for f0550: it builds).
2. **f0550**: game table, host, client dispatcher, pools, cap enforcement, no-record refusal.
3. Pickman moves in: **f0568** (mounted under its own name, entry points become start modules, mounted in the shared place). The three scaffold games are namespaced by their own view tickets (f0213, f0218, f0222) when those are revised, and join the shared place only when playable, because a card is playable exactly when the shared place contains its game (owner, 2026-12-08).
4. Portal: `Plays.luau` reserves, writes the record, teleports to the one game place; `Games.luau` and `Places.luau` read the game table.
5. **c0558**, **c0559**, **c0561** (narrow the tests that pin one place per game), then **c0210** revised to a two-place manifest and deploy onto the two existing places; **c0392**; **f0209** (the existing start place publishes the portal build instead of the lobby).
6. Pickman joins the contract: **f0187** (return to portal), **c0198** (arcade boards, keeps its existing stores), **c0204** (arcade input cores), **c0569** (receipts once per place).
7. **c0188**: retire the lobby place.

**Milestone A:** Beta is portal + game place. Pickman plays, pays (test mode), posts scores and returns. The other cards say "coming soon".

### Phase 3: the three games, one at a time
Each game's view ticket is revised: it no longer creates a place, it adds a module to the game place.

| Order | Game | Tickets | Notes |
|---|---|---|---|
| 1 | Snake solo | f0213 (view), f0215 (scores, revives) | simplest view; proves the contract on a second game |
| 2 | Invaders | f0218 (cannon view, solo + pair), f0219 | first real multiplayer; E5 |
| 3 | Asteroids | f0222 (cockpit view), f0223 | reuses Invaders' pair arrival; E7 wrap drawing |
| 4 | Snake arena | f0212 | E6 sets the cap; join mid-map |

Each ends with its card going live on Beta (**Milestones B, C, D, E**, in the table's order).

In parallel, independent of the above: Pickman polish (d0149, c0182, f0234, f0235, f0236, c0196, c0228, c0342, c0356).

### Phase 4: multiplayer hardening (new)
- Partner leaves or disconnects mid-game; the other plays on (already in the designs, needs runtime proof).
- Pair wait: timeout, cancel, invite declined, friend lands on the inviter's portal server.
- Arena: full server opens a new one; record expiry; late join.
- Teleport failure at any step returns the player to the portal with their paid play refunded (`Wallet.refund`).

### Phase 5: payment goes live (Milestone F)
- **f0169** extended from Pickman to the whole arcade **(new follow-up)**: live manifest, `PaidPlay="live"`, eight product ids (play + revive per game) written to both places.
- Recommended: a separate production experience from Beta, so stores and products never mix (owner's call; the alternative is taking the existing two places live).
- Runtime proof in live mode: one purchase per product, receipt granted once, revive consumed once, decline and timeout paths.
- Pricing badge wording per the owner's ruling on the "permanent sale" question.

### Phase 6: launch (new, Milestone G)
- Experience setup: icon, thumbnails, description, content questionnaire, per-place max players matching the caps, private servers off.
- Devices: keyboard, gamepad and touch checked in every game; phone performance pass.
- Sound and art: no tickets exist today. A minimal pass (per-game sounds, card previews, portal look) is planned here.
- Soft launch: live with a small audience, watch receipts, boards and teleport errors, then open.

## Experiments (all before the code that depends on them)

| Id | Question | Blocks |
|---|---|---|
| new | Does a reserved server reliably read its record by `PrivateServerId` at boot, before players arrive? | Phase 2 |
| E1+ | Does Rojo build one place from four homes plus the library? | Phase 2 |
| E5 | Party teleport of two players into one reserved server | Invaders, Asteroids pair |
| E6 | Snake arena player cap under load | f0212 |
| E10 | Solo cap per game under load: fill one server with solo sessions and set the cap below where it degrades (starts at 8; owner, 2026-12-08) | launch |
| E7 | Asteroids wrap drawing | f0222 |

## Critical files

- `arcade/src/shared/Places.luau`, `arcade/src/server/Catalog.luau`, `arcade/src/server/Receipts.luau`, new `arcade/src/server/Host.luau` + `arcade/src/shared/Logic/Host`
- `portal/src/server/Plays.luau`, `portal/src/shared/Games.luau`, `portal/src/shared/Modes.luau`, `portal/src/shared/Logic/Arena`, `portal/experience.json` (new), the game place project file (new), `portal/scripts/` (new, from c0210)
- `pickman/default.project.json`, `pickman/src/server/Main.server.luau`, `Returns.luau`, `Submits.luau`, `HiscoreStore.luau`, `pickman/scripts/lib/beta.luau`
- `<game>/default.project.json` and `<game>/src/{server,client}/Main.*` for snake, invaders, asteroids
- `arcade/architecture.md`, `portal/game-design.md`, each `game-design.md`
- `.github/workflows/deploy.yml`, `SETUP.md` (publishing steps)

## Verification

- Every ticket: its `check.sh` and specs. Pure logic (host decision, pools, caps) gets unit specs; the place gets place specs that only one game's code starts.
- Each milestone, on Beta through the existing Open Cloud runtime tests (`pickman/scripts/runtime-test.luau`, moving to `portal/scripts/`): portal → pick game → correct game starts → score reaches the board → return to portal.
- Negative runs: direct join to the game place is refused; missing record is refused; server over cap is refused.
- Multiplayer: two real accounts for pair and invite; a load run for the arena.
- Payment: test mode on Beta throughout; live-mode runtime suite before launch.

## What only the owner can do or decide

- Roblox: nothing to create on Beta (both places exist). For going live: create the eight products (play + revive per game), and decide whether live is the current experience or a separate production one (`pickman/game-design.md:17` left this open; the plan recommends separate, so test data and real purchases never mix).
- "5 R$ struck, 1 R$ sale" forever: keep, or change the wording (`portal/game-design.md:17`).
- Friendly fire in Invaders; friendly fire and ship bounce in Asteroids.
- Pickman tuning left open (blaster drop chance, shot grace).
- Whether Pickman ever gets shared mazes (the plan keeps it solo). Solo caps start at 8 and are set by the load test E10.
- How much sound and art the launch needs.
