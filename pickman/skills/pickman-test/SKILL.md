---
name: pickman-test
description: How pickman's game is tested - its spec tiers (unit, helper, contract, integration, scenario, place, runtime), the sim harness, the fake engine and the Roblox runtime tests, all from pickman's home. Read with zz-test (the gate, check.sh, the guards) before writing a game spec.
---

# Testing the game (pickman)

This is pickman's half of testing. The gate, the runner, `check.sh` files, sequestration, the affected-spec selector and the repository guards are z-nile's, in the zz-test skill, and bind here too. The arcade's projects extend this skill (`extends: pickman-test`, c0184): a rule changed here changes theirs, so a change names its effect on them.

## Running pickman's specs
Pickman's specs run from its home, `pickman/`: `cd pickman && lune run tests/run -- tests/unit/Maze`, or `pickman/check.sh` for pickman's whole gate (zz-test skill, Running tests). Every path below is relative to `pickman/`, where `pickman/.luaurc` points `@tests`, `@logic`, `@shared` and `@scripts` at pickman's own folders, and `@pickman_scripts` at portal's `scripts/` (c0210), where the deploy lives. `sim`, `place`, `fakeengine`, `moved` and `plain` are pickman's helpers; the assertions (`@tests/lib/t`) and `renamed` are shared, re-exported from `pickman/tests/lib/`, and so is `place` (the Rojo-built place, `z-nile/tests/lib/place.luau`, c0185). `@arcade` is the library's `src/shared` (`../arcade/src/shared`).

## Spec tiers
| dir | tier | may require |
|---|---|---|
| `tests/unit/<Feature>/` | one feature's behavior | only that feature (through its `init`) plus `@tests/lib/t` |
| `tests/helper/<helper>/` | one `tests/lib` helper's behavior (`tests/helper/plain/` for `tests/lib/plain.luau`) | only that helper (`@tests/lib/<helper>`), `@tests/lib/t`, its own fixtures under `@tests/fixtures/<helper>/` and `@lune/` builtins |
| `tests/contract/<Consumer>__<Provider>.spec.luau` | the Provider API exactly as the Consumer relies on it | the Provider only |
| `tests/integration/` | a few headless cross-feature checks that don't step time (see Simulations) | several features |
| `tests/scenario/` | story-style simulations through `@tests/lib/sim` | Logic features, `@tests/lib/sim`, `@tests/lib/t`, `@tests/fixtures/...`. Never adapters (they use Roblox globals) |
| `tests/runtime/` | scripts that run inside a real Roblox server of a published place, through Open Cloud's Luau Execution API (from `portal/`, the deploy's home since c0210, through `./zn run --time 600 -- lune run scripts/runtime-test -- --place <name> <version>`, because the PreToolUse hook refuses a bare `lune run` of it; `portal/experience.json` names each place's runtime folder: `tests/runtime/lobby/` holds the lobby's, run with `--place Portal <version>` while the start place publishes the lobby (c0064, c0210: before f0209, or after a rollback of it; the portal's own are `portal/tests/runtime/portal/`), and the shared game place's are portal's `tests/runtime/games/`, run with `--place Games <version>`; `tests/runtime/structure.luau` checks pickman's own place, which Beta no longer publishes). A merge runs `lune run scripts/cicd` from `portal/`, which publishes the CICD places and runs both suites. Each returns `"PASS"`, requires nothing, and is strict Luau | nothing (Roblox globals only, via `getfenv()`) |
| `tests/place/` | the Rojo-built DataModel, loaded headlessly via `@tests/lib/place` (structure, script classes, require resolution as Roblox does it). Selected for every change to what the place is built from: a project file of the home and every folder it maps, the library's included (c0185). `place.load()` is the game place, `place.load("lobby.project.json")` the lobby; each is built once per process | `@tests/lib/place` |

A spec file looks like this:
```lua
--!strict
local Maze = require("@logic/Maze")
local t = require("@tests/lib/t")

return t.spec("Maze.parse", function(it)
	it("rejects rows of unequal width", function()
		t.expect(function() Maze.parse({ "##", "#" }) end).toThrow("width")
	end)
end)
```
The assertions are `toBe`, `toEqual` (deep), `toBeNear`, `toBeTruthy` and `toThrow(pattern?)`, plus `t.assert(cond, msg?)`.

**Running an adapter's real source**: `@tests/lib/fakeengine` loads an adapter from a built place (`luau.load` with a fake environment) and runs it against a fake engine: instances whose remotes and attributes come from that place, signals whose handlers run in coroutines, `task.*` on a fake clock, and the real Logic. It covers what the lobby adapters use (f0061's design lists the surface). A spec that needs more extends the fake, without making it accept less, or more, than it does now.

**Pickman's two layouts** (c0650): until f0568 puts Pickman in the shared place, a spec that looks into the game place finds its parts through `@tests/lib/layout`, never by a literal path: `layout.get()` reads `default.project.json` once and gives the Logic root and require prefix, the remotes folder, the server and client folders and each side's entry (the legacy `Main` scripts, or f0568's `init` modules, which `layout.start` starts as their place does). A half-moved tree (both roots, neither, or entry files that do not match) is an error, never a fallback. The fake engine follows the built place it is given in the same way, and the lobby place keeps its own names.

**Pickman's two place layouts (c0649)**: until f0568 lands, a spec that finds Pickman's parts in the built place must pass on today's layout (`ReplicatedStorage.Shared`, `ReplicatedStorage.Remotes`, `ServerScriptService.Server`, `StarterPlayerScripts.Client`) and on f0568's namespaced one (`ReplicatedStorage.Pickman` with its `Remotes`, `ServerStorage.Games.pickman`, `ReplicatedStorage.Games.pickman`, a `Bootstrap.Main` on each side). Write each path in today's layout and go through `@tests/lib/moved`: `moved.find(game, path)` finds it as written or where f0568 moves it (a `Main` becomes its entry module), and a place that holds it at both is half-moved, an error and never a pick; `moved.boot(game, side)` is the script that runs at load, `moved.logic(spec)` names the feature of a Logic require under either alias, `moved.modules{...}` builds stub requires that answer both, and `moved.waitForRemotes(game, remotes)` builds a stub `ReplicatedStorage:WaitForChild` bound to the built place's layout (answering only `Remotes` on today's, or `Pickman` then `Remotes` on f0568's, raising for the other layout's, neither, or both). `moved` looks into a built place; what the project file maps (which layout, the entry files) is c0650's `@tests/lib/layout`, which the fake engine follows.

## Simulations (`@tests/lib/sim`)
`tests/lib/sim.luau` runs any **model** (`new(seed)`, `step(state, intents, tick)`, `observe(state)`, plus `name` and `tickRate`) for N ticks from a script of timed intents and expectations, and returns a trace. The game's Logic provides a model; `tests/fixtures/sim/walker.luau` is a small one.

**Tick semantics** (the contract every model must follow):
- Time `t` is the world after `t` steps. Time 0 is `model.new(seed)`.
- Step k moves the world from time k to time k+1.
- An intent at k is delivered in step k. Several intents at one tick arrive in script order; a step with none gets an empty list.
- Events returned by step k are visible at time k+1, so they are stamped `tick = k+1`.
- An expectation `at = t` is checked against the observation at time `t` (`at = 0` is the initial state). Per time the order is: record, check expectations, then `stopWhen`.

```lua
local sim = require("@tests/lib/sim")
local Walker = require("@tests/fixtures/sim/walker")
local t = require("@tests/lib/t")
local trace = sim.run(Walker, {
    seed = 1,
    ticks = sim.ticks(Walker, 0.5),
    script = { sim.intent(0, "R"), sim.expect(5, { x = 10 }, "reaches the wall") },
})
t.expect(sim.firstTick(trace, "Bump")).toBe(6)
```
- A table expectation is a partial match on top-level keys only; a function expectation gets a copy of the observation and fails by raising.
- Observations and intents are **deep-copied**: the harness snapshots each observation, and each run gets fresh copies of the scripted intents.
- **JSON-safe**: intents, observations and events must be JSON-safe (no functions, sparse arrays or NaN), because failures write a replay.
- Misuse (bad `ticks`, `seed` or `at`, an intent or expectation beyond the run) fails before any step.
- `sim.assertDeterministic` runs a scenario twice and names the first diverging tick. `sim.seeds(n)` and `sim.firstTick` support measurable proxies for feel: "an idle player is caught within N-M s across 20 seeds" goes here, not in Observed.
- **Replays**: a failure writes `.cache/sim/<model>-seed<seed>-tick<t>.json` (gitignored) and names it in the message. To debug, re-run it from a scratch spec: `sim.replay(Model, ".cache/sim/…json")`. It re-runs the model, so a `print` in the model works; for a step error the failing step runs again and re-raises.
- **`sim.bench`** steps N worlds interleaved, like the server, and returns elapsed seconds. Budgets are the one **timing exception** to "no wall-clock time": keep a margin of at least 50x over the measured cost.

**Choosing a tier**: anything driven through `@tests/lib/sim`, including whole-level simulations, goes in `tests/scenario/`. `tests/integration/ is for` cross-feature checks that don't step time. A spec of a `tests/lib` helper itself goes in `tests/helper/<helper>/`, never in `tests/unit/`; a spec driven through `@tests/lib/sim` stays in `tests/scenario/` (sim's own `harness.spec` there included). `tests/meta/architecture.spec.luau` enforces the helper tier's and the unit tier's helper rules on the files each require resolves to (`tests/meta/tiers.luau`): a unit spec loads no `tests/lib` helper but `@tests/lib/t` (c0170).

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
