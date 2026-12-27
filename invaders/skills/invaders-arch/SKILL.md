---
name: invaders-arch
extends: pickman-arch
description: Code structure rules for invaders's game (first-person Space Invaders: pure Logic features vs thin Roblox adapters, the same require rules as pickman's, server authority, and how it uses the arcade library). Read before designing or writing anything in invaders/src/. The tooling's own rules are in zz-arch.
---

# Architecture (invaders)

Invaders is a game of the arcade, in its home `invaders/`: every path in this skill is relative to `invaders/`, where its specs and `check.sh` files run (`invaders/src/shared/Logic/...` in the repository). Its product decisions are `invaders/game-design.md` and binding; its map of features and their dependencies is `invaders/architecture.md`.

## The rules are pickman's
Read `pickman/skills/pickman-arch/SKILL.md` first. Its Layout rows, Rules 1 to 8 and Design checklist are invaders's too, as written, with the changes below. Invaders keeps no copy of them: a change to a rule is made there once and applies here, and a rule that must differ for invaders is stated in this skill instead. Pickman's examples (its maze, ghosts and lobby) are pickman's: the same rules apply to invaders's own features.

## Layout (Rojo: `default.project.json` is the game place)
| path | Roblox location | contains |
|---|---|---|
| `src/shared/Logic/<Feature>/` | ReplicatedStorage.Invaders.Logic | **pure game logic**, as pickman's |
| `src/shared/` (outside Logic) | ReplicatedStorage.Invaders | shared adapters: types, config tables, and `ReplicatedStorage.Invaders.Remotes`. ModuleScripts only |
| `src/server/` | ServerStorage.Games.invaders | server adapters. `init.luau` exports `start(context)` with zero load-time side effects (no `*.server.luau`) |
| `src/client/` | ReplicatedStorage.Games.invaders | client adapters: camera, input, rendering, HUD. `init.luau` exports `start()` with zero load-time side effects (no `*.client.luau`) |
| `src/bootstrap/server/` | ServerScriptService.Bootstrap | standalone server bootstrap (`Main.server.luau`, never mounted in `portal/games.project.json`) |
| `src/bootstrap/client/` | StarterPlayerScripts.Bootstrap | standalone client bootstrap (`Main.client.luau`, never mounted in `portal/games.project.json`) |

`tests/meta/architecture.spec.luau` enforces the structural rules here: it runs pickman's meta spec from this home, so it reads `invaders/src` and `invaders/architecture.md`.

## Changes to pickman's rules
1. **Arcade features are leaves that adapters wire in** (`arcade/architecture.md`). Invaders's Logic never requires arcade Logic: an arcade feature reaches Logic as a parameter (an RNG, a store, a travel status), and an adapter requires it through `@game/ReplicatedStorage/Arcade/...` (server adapters also `@game/ServerStorage/Arcade/...`). The gate holds it (c0185): `tests/meta/architecture.spec` fails a Logic require that resolves outside the home, `@game/ServerStorage/...` is allowed from a server root only, and a spec reaches the library as `@arcade/Logic/<Feature>`.
2. **The server is authoritative** (rule 7) for invaders's state; the clients send intents and render.

## Design checklist (answer these in every invaders issue's Design section)
Pickman's checklist, answered for invaders:
- **Scalability**: the shots, aliens and barrier blocks on the field, for one player or two (game-design.md, 2 players).
- **Maintainability**: waves, formations and barriers are data tables (game-design.md, Solo and 2 players).
- **Usability**: how it feels and the developer API; readable from the cannon's seat: the radar covers what the view does not (game-design.md, The field and view).
- **Touched modules**: the exact paths, used for spend attribution and for choosing affected tests.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
