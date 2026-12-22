---
name: pickman-arch
description: Code structure rules for pickman's game (strict Luau, pure Logic features vs thin Roblox adapters, require rules, dependency direction, server authority). Read before designing or writing anything in pickman/src/. The tooling's own rules are in zz-arch.
---

# Architecture (pickman)

## Layout (Rojo: `default.project.json` is the game place, `lobby.project.json` the lobby)
The game is pickman's, in its home `pickman/` (c0120): every path in this skill is relative to `pickman/`, where its specs and `check.sh` files run (`pickman/src/shared/Logic/...` in the repository). Its product decisions are `pickman/game-design.md` and binding; its map of features and their dependencies is `pickman/architecture.md`. The arcade's projects extend this skill (`extends: pickman-arch`, c0184): a rule changed here changes theirs, so a change names its effect on them.
| path | Roblox location | contains |
|---|---|---|
| `src/shared/Logic/<Feature>/` | ReplicatedStorage.Pickman.Logic | **pure game logic**: no engine access, fully unit-tested in Lune |
| `src/shared/` (outside Logic) | ReplicatedStorage.Pickman | shared adapters: types, config tables, and `ReplicatedStorage.Pickman.Remotes`. ModuleScripts only: `tests/place` enforces no Script or LocalScript under ReplicatedStorage |
| `src/server/` | ServerStorage.Games.pickman | server adapters. `init.luau` exports `start(context)` with zero load-time side effects (no `*.server.luau`) |
| `src/client/` | ReplicatedStorage.Games.pickman | client adapters: camera, input, rendering, HUD. `init.luau` exports `start()` with zero load-time side effects (no `*.client.luau`) |
| `src/bootstrap/server/` | ServerScriptService.Bootstrap | standalone server bootstrap (`Main.server.luau`, never mounted in `portal/games.project.json`) |
| `src/bootstrap/client/` | StarterPlayerScripts.Bootstrap | standalone client bootstrap (`Main.client.luau`, never mounted in `portal/games.project.json`) |
| `src/lobby/server/` | ServerScriptService.Lobby (lobby place) | the lobby's server adapters: the start request and the teleport. `Main.server.luau` boots them |
| `src/lobby/client/` | StarterPlayerScripts.Lobby (lobby place) | the lobby's screen. `Main.client.luau` boots it |

Both Pickman standalone (`default.project.json`) and the shared game place (`portal/games.project.json`) mount `src/shared` as `ReplicatedStorage.Pickman` (with `ReplicatedStorage.Pickman.Remotes`), `src/server` as `ServerStorage.Games.pickman`, and `src/client` as `ReplicatedStorage.Games.pickman` (f0568). Sibling arcade projects (`portal`, `snake`, `invaders`, `asteroids`, `artillery`) keep their own layouts until their hosting tickets move them. The lobby place keeps `src/shared` as `ReplicatedStorage.Shared` and `ReplicatedStorage.Remotes` until it is retired. A further place is a further `<name>.project.json` and `src/<name>/`; the place harness (`z-nile/tests/lib/place.luau`, which every home's `tests/lib/place.luau` re-exports) reads its script roots from the project file, and the selector (`graph.placeInputs`) from every `$path` in the home's project files, so neither needs to learn it (c0185). A place maps the arcade library with `ReplicatedStorage.Arcade` = `../arcade/src/shared` and `ServerStorage.Arcade` = `../arcade/src/server`; `portal/games.project.json` also mounts hosted games' `../<game>/src/{shared,server,client}` alongside `../arcade/src/{shared,server}`.

## Rules (most are enforced by `tests/meta/architecture.spec.luau`)
1. **`--!strict` is the first line of every Luau file.**
2. **Logic is pure.**
   - Files under `src/shared/Logic` never mention `game`, `workspace`, `Instance`, `script` or `Enum`, and never touch the Roblox engine.
   - Time, randomness and input come in as parameters (for example `dt`, an RNG object, or intent values). That's what makes them deterministic and testable.
3. **Adapters are thin.**
   - They translate engine events into Logic calls, and Logic state into Instances.
   - Any branching an adapter does that could be wrong belongs in Logic.
   - Anything that has to be checked in Studio stays small and goes in the issue's Observed criteria.
4. **A feature is a directory with an `init.luau`, which is its public API.**
   - Other code requires a feature only through `init`: `require("../Maze")`, never `require("../Maze/Grid")`.
   - A feature's own files use `require("@self/…")` or `./…`.
5. **Requires are string literals, with relative paths, `@self` or `@game/ReplicatedStorage/`.**
   - Roblox and Lune resolve relative paths and `@self` the same way (not `@game`, which Lune can't resolve; that's why adapters are never required from `tests/`). Inside `init.luau`, `./X` means a *sibling of the feature directory*.
   - `.luaurc` aliases (`@logic`, `@shared`, `@arcade`, `@tests`, `@scripts`, `@znile`) are only for `tests/`, `scripts/` and `z-nile/`, because Roblox doesn't read `.luaurc`. `@znile` names `z-nile/` (an alias can't hold a hyphen). `@arcade` is the library's `src/shared` (`../arcade/src/shared`): a spec reaches an arcade feature as `@arcade/Logic/<Feature>`, the Roblox path `ReplicatedStorage.Arcade.Logic.<Feature>` without its service (c0185).
   - `src` reaches another Rojo root only through Roblox's built-in alias, across Rojo roots: e.g. an adapter's `require("@game/ReplicatedStorage/Pickman/Logic/Session")` (unhosted sibling arcade games keep `Shared` until moved). Within one root, use relative paths or `@self`.
   - `@game` requires in `src` go only into ReplicatedStorage, and from a server file (one that every place of the home that maps it, each `*.project.json`, puts under a `ServerScriptService` or `ServerStorage` node, and at least one place maps) also into `ServerStorage` (`@game/ServerStorage/Arcade/...`, c0185). `ServerStorage` and `ServerScriptService` never replicate to clients, so a client or shared file requiring there fails at runtime; running client scripts are clones under `Players.<p>.PlayerScripts`, so a require into `StarterPlayer` loads a second, separate module instance. The resolvers can't tell these apart, so `tests/meta` enforces the rule through `graph.srcAliasAllowed`.
   - Logic never uses `@game`: the engine-word rule in `tests/meta` already rejects the word `game` in Logic files. `tests/place` and `tests/meta` both resolve `@game` through the project file that maps the requiring file, `default.project.json` first (c0648). Logic never requires outside its home either: a relative path into another home resolves on disk (Lune, the graph) but not in Roblox's instance tree, and the instance-tree spelling resolves in Roblox but not on disk, so an arcade feature reaches Logic as a parameter an adapter passes in, and `tests/meta` fails any Logic require that resolves outside the home (c0185).
   - No dynamic requires in `src/`.
6. **Dependencies between features must be declared** in the ```` ```deps ```` block of `pickman/architecture.md` (`architecture.md` from pickman's home; `Consumer -> Provider`), and the graph must stay acyclic.
   - Adding an edge is a design decision, made in z-design and not during execution.
7. **Server is authoritative** for game state: score, pellets, ghost positions, lives.
   - Clients send intents and render.
   - Anything a client could lie about is validated on the server.
8. **Types**:
   - Export public types from the feature's `init.luau` (`export type MazeGrid = …`).
   - Avoid `any` except at engine boundaries in adapters.

## Design checklist (answer these in every issue's Design section)
- **Scalability**:
  - What is the per-frame and per-tick cost, and how does it grow with the maze size, the ghost count or the player count?
  - What gets replicated, and how often?
- **Maintainability**:
  - Where does the next similar thing plug in: a new ghost, a new maze, a new power-up?
  - Is the behavior driven by data tables rather than by branching?
- **Usability**: two aspects.
  - How it feels for the player: readable, fair and responsive.
  - The developer API: small, typed, and hard to misuse.
- **Touched modules**: the exact paths, used for spend attribution and for choosing affected tests.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
