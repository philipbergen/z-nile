---
name: portal-arch
extends: pickman-arch
description: Code structure rules for the portal (the experience's start place - a carousel of the games with price badges and each game's boards - pure Logic features vs thin Roblox adapters, pickman's require rules, server authority, and how it uses the arcade library). Read before designing or writing anything in portal/src/. The tooling's own rules are in zz-arch.
---

# Architecture (portal)

The portal is the arcade's start place, in its home `portal/`: every path in this skill is relative to `portal/`, where its specs and `check.sh` files run (`portal/src/shared/Logic/...` in the repository). Its product decisions are `portal/game-design.md` and binding; its map of features and their dependencies is `portal/architecture.md`.

## The rules are pickman's
Read `pickman/skills/pickman-arch/SKILL.md` first. Its Layout rows, Rules 1 to 8 and Design checklist are the portal's too, as written, with the changes below. The portal keeps no copy of them: a change to a rule is made there once and applies here, and a rule that must differ for the portal is stated in this skill instead. Pickman's examples (its maze, ghosts and lobby) are pickman's.

## Layout (Rojo: `default.project.json` is the start place, `games.project.json` the shared game place)
| path | Roblox location | contains |
|---|---|---|
| `src/shared/Logic/<Feature>/` | ReplicatedStorage.Shared.Logic | **pure logic**: what a card shows, the carousel's position, the badge for a game's state |
| `src/shared/` (outside Logic) | ReplicatedStorage.Shared | shared adapters: types, remotes, config tables (the badge text is one config table). ModuleScripts only |
| `src/server/` | ServerScriptService.Server | server adapters: reading the boards, granting a play, the teleport. `Main.server.luau` boots them |
| `src/client/` | StarterPlayerScripts.Client | client adapters: the carousel, the cards, input. `Main.client.luau` boots them |
| `src/games/server/` | ServerScriptService.Host | the shared place's one server script, which starts the arcade's Host |
| `src/games/client/` | StarterPlayerScripts.Dispatch | the client dispatcher, which starts the hosted game's client entry |

`tests/meta/architecture.spec.luau` enforces the structural rules here: it runs pickman's meta spec from this home, so it reads `portal/src` and `portal/architecture.md`.

## Changes to pickman's rules
1. **Arcade features are leaves that adapters wire in** (`arcade/architecture.md`). The portal's Logic never requires arcade Logic: an arcade feature (the boards, paid play, travel) reaches Logic as a parameter, and an adapter requires it through `@game/ReplicatedStorage/Arcade/...` (server adapters also `@game/ServerStorage/Arcade/...`). The gate holds it (c0185): `tests/meta/architecture.spec` fails a Logic require that resolves outside the home, `@game/ServerStorage/...` is allowed from a server root only, and a spec reaches the library as `@arcade/Logic/<Feature>`.
2. **The server is authoritative** for what a player may do: a play is granted once, on the server (ProcessReceipt), and TeleportData is never trusted (game-design.md, Purchase).

## Design checklist (answer these in every portal issue's Design section)
Pickman's checklist, answered for the portal:
- **Scalability**: the DataStore reads for every game's boards (the experiment E3 in `arcade/architecture.md`) and the cards on screen.
- **Maintainability**: a game is one entry of a config table (its card, its badge, its place id); the badge text is in one table so it changes without code (game-design.md, the open pricing item).
- **Usability**: scrolling by key, wheel, swipe and gamepad, and every badge state (game-design.md, Each card shows).
- **Touched modules**: the exact paths, used for spend attribution and for choosing affected tests.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
