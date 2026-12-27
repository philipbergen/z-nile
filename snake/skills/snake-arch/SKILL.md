---
name: snake-arch
extends: pickman-arch
description: Code structure rules for snake's game (first-person Snake: pure Logic features vs thin Roblox adapters, the same require rules as pickman's, server authority, and how it uses the arcade library). Read before designing or writing anything in snake/src/. The tooling's own rules are in zz-arch.
---

# Architecture (snake)

Snake is a game of the arcade, in its home `snake/`: every path in this skill is relative to `snake/`, where its specs and `check.sh` files run (`snake/src/shared/Logic/...` in the repository). Its product decisions are `snake/game-design.md` and binding; its map of features and their dependencies is `snake/architecture.md`.

## The rules are pickman's
Read `pickman/skills/pickman-arch/SKILL.md` first. Its Layout rows, Rules 1 to 8 and Design checklist are snake's too, as written, with the changes below. Snake keeps no copy of them: a change to a rule is made there once and applies here, and a rule that must differ for snake is stated in this skill instead. Pickman's examples (its maze, ghosts and lobby) are pickman's: the same rules apply to snake's own features.

## Layout (Rojo: `default.project.json` is the standalone place; `portal/games.project.json` mounts the shared place)
| path | Roblox location | contains |
|---|---|---|
| `src/shared/Logic/<Feature>/` | ReplicatedStorage.Snake.Logic | **pure game logic**, as pickman's |
| `src/shared/` (outside Logic) | ReplicatedStorage.Snake | shared adapters: types, remotes (`ReplicatedStorage.Snake.Remotes`), config tables. ModuleScripts only |
| `src/server/` | ServerStorage.Games.snake | server adapters. `init.luau` exports `start(context)` with zero load-time side effects (no `*.server.luau`) |
| `src/client/` | ReplicatedStorage.Games.snake | client adapters: camera, input, rendering, HUD. `init.luau` exports `start()` with zero load-time side effects (no `*.client.luau`) |
| `src/bootstrap/server/` | ServerScriptService.Bootstrap | standalone server bootstrap (`Main.server.luau`, never mounted in `portal/games.project.json`) |
| `src/bootstrap/client/` | StarterPlayerScripts.Bootstrap | standalone client bootstrap (`Main.client.luau`, never mounted in `portal/games.project.json`) |

`tests/meta/architecture.spec.luau` enforces the structural rules here: it runs pickman's meta spec from this home, so it reads `snake/src` and `snake/architecture.md`.

## Changes to pickman's rules
1. **Arcade features are leaves that adapters wire in** (`arcade/architecture.md`). Snake's Logic never requires arcade Logic: an arcade feature reaches Logic as a parameter (an RNG, a store, a travel status), and an adapter requires it through `@game/ReplicatedStorage/Arcade/...` (server adapters also `@game/ServerStorage/Arcade/...`). The gate holds it (c0185): `tests/meta/architecture.spec` fails a Logic require that resolves outside the home, `@game/ServerStorage/...` is allowed from a server root only, and a spec reaches the library as `@arcade/Logic/<Feature>`.
2. **The server is authoritative** (rule 7) for snake's state; the clients send intents and render.

## Design checklist (answer these in every snake issue's Design section)
Pickman's checklist, answered for snake:
- **Scalability**: the step cost and the snapshot bytes grow with the players in an arena and the arena's side; the cap is set by the load experiment (game-design.md, Players).
- **Maintainability**: the snake's step is data tables (maps, speeds, food values; game-design.md, Maps and Food).
- **Usability**: how it feels and the developer API; readable in first person: the minimap and the eased turns (game-design.md, Arena and view).
- **Touched modules**: the exact paths, used for spend attribution and for choosing affected tests.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
