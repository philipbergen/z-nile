---
name: asteroids-arch
extends: pickman-arch
description: Code structure rules for asteroids's game (first-person Asteroids: pure Logic features vs thin Roblox adapters, the same require rules as pickman's, server authority, and how it uses the arcade library). Read before designing or writing anything in asteroids/src/. The tooling's own rules are in zz-arch.
---

# Architecture (asteroids)

Asteroids is a game of the arcade, in its home `asteroids/`: every path in this skill is relative to `asteroids/`, where its specs and `check.sh` files run (`asteroids/src/shared/Logic/...` in the repository). Its product decisions are `asteroids/game-design.md` and binding; its map of features and their dependencies is `asteroids/architecture.md`.

## The rules are pickman's
Read `pickman/skills/pickman-arch/SKILL.md` first. Its Layout rows, Rules 1 to 8 and Design checklist are asteroids's too, as written, with the changes below. Asteroids keeps no copy of them: a change to a rule is made there once and applies here, and a rule that must differ for asteroids is stated in this skill instead. Pickman's examples (its maze, ghosts and lobby) are pickman's: the same rules apply to asteroids's own features.

## Layout (Rojo: `default.project.json` is the standalone game place)
| path | Roblox location | contains |
|---|---|---|
| `src/shared/Logic/<Feature>/` | ReplicatedStorage.Asteroids.Logic | **pure game logic**, as pickman's |
| `src/shared/` (outside Logic) | ReplicatedStorage.Asteroids | shared adapters: types, config tables, and `ReplicatedStorage.Asteroids.Remotes`. ModuleScripts only |
| `src/server/` | ServerStorage.Games.asteroids | server adapters. `init.luau` exports `start(context)` with zero load-time side effects (no `*.server.luau`) |
| `src/client/` | ReplicatedStorage.Games.asteroids | client adapters: camera, input, rendering, HUD. `init.luau` exports `start()` with zero load-time side effects (no `*.client.luau`) |
| `src/bootstrap/server/` | ServerScriptService.Bootstrap | standalone server bootstrap (`Main.server.luau`, never mounted in `portal/games.project.json`) |
| `src/bootstrap/client/` | StarterPlayerScripts.Bootstrap | standalone client bootstrap (`Main.client.luau`, never mounted in `portal/games.project.json`) |

`tests/meta/architecture.spec.luau` enforces the structural rules here: it runs pickman's meta spec from this home, so it reads `asteroids/src` and `asteroids/architecture.md`.

## Changes to pickman's rules
1. **Arcade features are leaves that adapters wire in** (`arcade/architecture.md`). Asteroids's Logic never requires arcade Logic: an arcade feature reaches Logic as a parameter (an RNG, a store, a travel status), and an adapter requires it through `@game/ReplicatedStorage/Arcade/...` (server adapters also `@game/ServerStorage/Arcade/...`). The gate holds it (c0185): `tests/meta/architecture.spec` fails a Logic require that resolves outside the home, `@game/ServerStorage/...` is allowed from a server root only, and a spec reaches the library as `@arcade/Logic/<Feature>`.
2. **The server is authoritative** (rule 7) for asteroids's state; the clients send intents and render.

## Design checklist (answer these in every asteroids issue's Design section)
Pickman's checklist, answered for asteroids:
- **Scalability**: the rocks, shots and saucers on a wrapping field, for one player or two, and the tiled drawing of the wrap (game-design.md, The field and view).
- **Maintainability**: rocks, saucers and waves are data tables (game-design.md, Rules).
- **Usability**: how it feels and the developer API; readable from the cockpit: the radar and the rear-danger glow (game-design.md, The field and view).
- **Touched modules**: the exact paths, used for spend attribution and for choosing affected tests.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
