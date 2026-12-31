# Architecture map

These are the features in `src/shared/Logic/` and the directions they are allowed to depend on each other. `tests/meta/architecture.spec.luau` enforces this: every require from one feature to another must be listed below, and the list must not contain a cycle.

This file changes only through a `ticket-prep` design, never during execution unless that raft's design says so.

## Features

| Feature | Responsibility |
|---|---|
| Maze | The tile grid: built-in layouts, parsing and validation, tile kinds, passability per agent, neighbours with wrap, heading conventions (R0004, f0011); a copy with one wall opened, a picked hole (f0126) |
| Movement | Rail movement of one player through a Maze: sub-tile position, buffered turns, stops, Back, tunnels, tile entry (R0004, f0012); stopping on a centre, going on again and the distance to the next centre, for a wall pick (f0126) |
| Levels | The one table of per-level parameters: player speed factors, frightened time, flashes, and (R0010) the ghost speeds, the scatter/chase schedule, the house release limits and the slower-ghosts tuning factor; classic values (R0009, f0018; R0010) |
| Pellets | The pellets of one maze instance: what is left, eating, reset, points and the eating-pause distance (R0009, f0016) |
| Game | One player's run as a state machine: ready, playing, dying, level clear, game over; lives, level, score, extra life, the frightened counter (R0009, f0018; f0017); a power period lengthened by a factor, the long ghost pill (f0126) |
| Ghosts | The four classic ghosts of one maze instance as pure state: navigation and targets, the scatter/chase schedule and frightened mode, the ghost house and its release rules, contacts with the player, the classic layout's ghost data and the injected draw function they use (R0010, f0020 f0021 f0022 f0023; c0204); the eaten chain also restarts when the power runs out (R0035, f0100); walking the maze each step's input hands it, a copy with picked holes open (f0126) |
| Awareness | How the player senses ghosts they cannot see, engine-free: the radar around the player and the edge indicators that grow and brighten as a ghost nears along the maze (R0010, f0033); the eight edge glows, their sectors and boxes (R0035, f0102) |
| Blaster | The ghost blaster's shots: the drop roll via an injected draw function when a ghost is eaten, at most three held, the fire intents, and which active ghost a shot along the grid hits (R0035, f0100; c0204); a shot granted outright, the blaster boon (f0126) |
| Hop | The spy hop counted in steps: when a hop may start, the eye's rise through it, and the airborne window over the wall tops in which no ghost meets the player and no pellet is eaten; the hop intent (R0035, f0101); a hop of a given length, the long hop of the jumps boon (f0126); the eye held at the top of a hop while a READY pause runs, and its landing as play starts (f0234) |
| Boost | The speed boost escape counted in steps: when a boost may start, which steps are boosted, the boosted step's speed capped at a tile, the HUD's status, the double-tap fold over real seconds and the camera's widening; the boost intent (f0143) |
| Pad | The gamepad map (f0146, c0204): Pickman's buttons mapped to the keys' actions, `Pad.CONTINUE`, and `Pad.DIRS`/`Pad.intent` mapping Arcade directions to movement intents; generic stick folds, look rates and controller tracking live in `Arcade/Logic/Pad` |
| Best | A player's best level reached and the start level chosen in the lobby: the stored record's shape and its reading, the levels a run may start on, the claim, the lobby's level picker and its keys; the store is the adapters' (f0148) |
| Picks | Risky wall picks: which walls can be marked, the three marked walls and their roll via an injected draw function, the wall a player beside one would pick, how long a pick takes, the six boons and their roll; the pick intent (f0126; c0204) |
| Session | One maze instance: players, validated and rate-limited intents, fixed-tick stepping, versioned snapshots, the server's fixed-step clock, and injected `draws` for Ghosts, Blaster and Picks (R0004, f0013; c0204); fire intents, shots and drops (R0035, f0100); the hop intent and the airborne player (R0035, f0101); the pick intent, a pick stood and wasted, the picked holes in each member's maze, the boons granted, and the walls, pick and boon in the frame (f0126) |
| Hud | What the heads-up display shows and how big: score, level, lives, power share; viewport layout, including an optional safe-area inset (R0015, f0019; R0012, f0029); the shot bars after the lives (R0035, f0100); the pick's progress and the boon banner, and where they go (f0126); the boost's chevron after the shot bars (f0143) |
| Flow | The overlay of each run phase: READY!, the dying fade, the level-clear flash, GAME OVER with the results and the way back to the portal (R0015, f0031; R0034, f0065); owns `TravelPhase`, `REVIVES`, and `revivesText` directly (f0186, c0188) |
| Touch | The phone's controls as a pure fold over begin, move and end (d0149, c0204, replacing R0012's swipes, drag look and snap and f0110's JUMP): a steer circle whose pull folds through an injected `SteerFold` (Arcade's `Pad.steer`/`steerStart`) and `Pad.intent` into turn intents, a look circle whose pull points the view and whose tap hops, FIRE and PICK buttons; one finger per control, nothing elsewhere; `Touch.buttons` places them in the HUD's safe rectangle and `Touch.blocks` places HUD blocks; screen-pixel conversion lives in `Arcade/Logic/Touch` |
| View | First-person presentation math, engine-free: world scale, wall geometry, heading yaw, interpolation and `lookDir`/`pointQuarters`/`pointStep`/`aim`, key map (R0004, f0014; c0204); pellet placement and pulse (R0015, f0030); the lowered walls and the ghost body (R0035, f0101), the ghost colours and the beam's end (f0100, f0102), the new keys and the shot's aim (f0104); the pick key and its wire string, the marked walls' runs, the frame's maze with its holes and the walls key (f0126); the power pellets' beacons, the raised-eye rule and the beacons' clearance (f0235); the regular pills' region glows and dimming (f0236); generic free look, smoothing, arrows and alpha live in `Arcade/Logic/Look` |

Paid play is the arcade library's (`arcade/.tracker/architecture.md`, PaidPlay and Receipts, f0201), since c0202: Pickman's adapters (the game place's `Continues`, the lobby's `Paid`) wire its `Wallet` and `Receipts` in as the title `pickman`, and pickman's Logic takes what it needs as parameters (`Lobby.payLine`'s status and price words); no feature here requires it.

Travel is the arcade library's (`arcade/architecture.md`, Travel and Places, f0199), since c0200: Pickman's adapters (`Starts`, `LobbyView`, `Continues`, `Returns`) require `@game/ReplicatedStorage/Arcade/Logic/Travel`, and pickman's Logic (`Lobby`, `Flow`) takes `TravelPhase` (`"idle" | "going" | "cooling"`) as a parameter; no feature here requires it.

Hiscores is the arcade library's (`arcade/architecture.md`, f0197), since c0198: Pickman's server adapters (`Submits`, `Ranks`, `lobby/server/Boards`) require `@game/ReplicatedStorage/Arcade/Logic/Hiscores`, `@game/ReplicatedStorage/Arcade/HiscoreGames` and `@game/ServerStorage/Arcade/Boards` (`Boards.open(HiscoreGames.pickman.prefix)`, prefix `""`, keeping `Hiscores`, `HiscoreEntries` and `HiscoreTop`); no feature here requires it.

Input and randomness cores (`Rng`, `Pad`, `Touch`, `Look`) live in `arcade/src/shared/Logic/` (f0203), since `c0204`: Pickman's adapters (`Sessions`, `Pads`, `Sticks`, `Camera`, `Controls`, `HudView`, `GhostView`) require `@game/ReplicatedStorage/Arcade/Logic/Rng`, `@game/ReplicatedStorage/Arcade/Logic/Pad`, `@game/ReplicatedStorage/Arcade/Logic/Touch`, and `@game/ReplicatedStorage/Arcade/Logic/Look`, injecting `Rng.draw` streams into `Session`/`Ghosts`/`Blaster`/`Picks` and Arcade `Pad.steer`/`Pad.steerStart` into `Touch.track`; no feature here requires them.

Shared game place mounting (`f0568`): Pickman mounts under `ReplicatedStorage.Pickman` (with `ReplicatedStorage.Pickman.Remotes`), `ServerStorage.Games.pickman` (`src/server/init.luau`), and `ReplicatedStorage.Games.pickman` (`src/client/init.luau`) in both `pickman/default.project.json` (with standalone `src/bootstrap/{server,client}/Main.*.luau`) and `portal/games.project.json`. Cross-project exception (`Decided with the user, 2026-12-17`): `f0568` wires the 3 `portal/` files (`portal/games.project.json`, `portal/src/games/server/Main.server.luau`, `portal/src/games/client/Main.client.luau`) alongside its `pickman/` changes.

## Allowed dependencies

One `Consumer -> Provider` per line.

```deps
Awareness -> Maze
Blaster -> Maze
Flow -> Game
Flow -> Session
Game -> Levels
Ghosts -> Levels
Ghosts -> Maze
Ghosts -> Movement
Hud -> Levels
Hud -> Session
Movement -> Maze
Pad -> Movement
Pad -> View
Pellets -> Maze
Picks -> Maze
Picks -> Movement
Session -> Blaster
Session -> Boost
Session -> Game
Session -> Hop
Session -> Ghosts
Session -> Levels
Session -> Maze
Session -> Movement
Session -> Pellets
Session -> Picks
Touch -> Pad
View -> Maze
View -> Movement
View -> Pellets
View -> Picks
View -> Session
```
