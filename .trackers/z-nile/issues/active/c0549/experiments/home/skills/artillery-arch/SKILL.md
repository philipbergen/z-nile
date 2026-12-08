---
name: artillery-arch
extends: pickman-arch
description: Code structure rules for artillery's game (a first-person 3D tank duel: pure Logic features vs thin Roblox adapters, the same require rules as pickman's, server authority and fog of war, and how it uses the arcade library). Read before designing or writing anything in artillery/src/. The tooling's own rules are in zz-arch.
---

# Architecture (artillery)

Artillery is a game in its home `artillery/`: every path in this skill is relative to `artillery/`, where its specs and `check.sh` files run (`artillery/src/shared/Logic/...` in the repository). Its product decisions are `artillery/game-design.md` and binding; its map of features and their dependencies is `artillery/architecture.md`.

## The rules are pickman's
Read `pickman/skills/pickman-arch/SKILL.md` first. Its Layout rows, Rules 1 to 8 and Design checklist are artillery's too, as written, with the changes below. Artillery keeps no copy of them: a change to a rule is made there once and applies here, and a rule that must differ for artillery is stated in this skill instead. Pickman's examples (its maze, ghosts and lobby) are pickman's: the same rules apply to artillery's own features.

## Layout (Rojo: `default.project.json` is the game place)
| path | Roblox location | contains |
|---|---|---|
| `src/shared/Logic/<Feature>/` | ReplicatedStorage.Shared.Logic | **pure game logic**, as pickman's |
| `src/shared/` (outside Logic) | ReplicatedStorage.Shared | shared adapters: types, remotes, config tables. ModuleScripts only |
| `src/server/` | ServerScriptService.Server | server adapters. `Main.server.luau` boots them |
| `src/client/` | StarterPlayerScripts.Client | client adapters: camera, input, rendering, HUD. `Main.client.luau` boots them |

`tests/meta/architecture.spec.luau` enforces the structural rules here: it runs pickman's meta spec from this home, so it reads `artillery/src` and `artillery/architecture.md`.

## Changes to pickman's rules
1. **Arcade features are leaves that adapters wire in** (`arcade/architecture.md`). Artillery's Logic never requires arcade Logic: an arcade feature reaches Logic as a parameter (an RNG, a store, a travel status), and an adapter requires it through `@game/ReplicatedStorage/Arcade/...` (server adapters also `@game/ServerStorage/Arcade/...`). The gate holds it (c0185): `tests/meta/architecture.spec` fails a Logic require that resolves outside the home, `@game/ServerStorage/...` is allowed from a server root only, and a spec reaches the library as `@arcade/Logic/<Feature>`.
2. **The server is authoritative** (rule 7) for artillery's state; the clients send intents and render. Under fog of war the server never sends a client what that player has not seen (game-design.md: "The server never sends hidden state to a client").

## Design checklist (answer these in every artillery issue's Design section)
Pickman's checklist, answered for artillery:
- **Scalability**: the terrain grid of ground columns, its craters and falling tanks, the shells in flight and the recorded shots, for a bot match and a live 1v1 (game-design.md, Proposed starting points).
- **Maintainability**: each round is data plus its flight and blast behaviour, so a new round is added without new rules (game-design.md, Arsenal).
- **Usability**: how it feels and the developer API; every action has a keyboard, gamepad and touch control, and the stale map, the ghost tank and the missile-cam read from the cockpit (game-design.md).
- **Touched modules**: the exact paths, used for spend attribution and for choosing affected tests.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
