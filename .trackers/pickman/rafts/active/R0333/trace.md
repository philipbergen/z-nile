# Trace: R0333

Commit: 178e0c6c99329ddef69163dcf4a2345fa596f48f

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0649:P1: The 39 acceptance specs named under c0649 in f0568's Overrides line, the 9 `pickman/tests/place/*.spec.luau` specs and `pickman/tests/runtime/structure.luau` hard-code today's main layout paths, so they fail on f0568's namespaced Pickman layout. |  |  |  |
| c0649:S1: Each of those specs resolves its paths through a shared helper that tries the legacy location first and then the f0568 namespaced one, so every behavioral check passes on both layouts; the only expected values edited are SHA-256 digest pins that name a changed spec file and layout-derived path literals (such as the `ReplicatedStorage/Shared` mapping in `c0041/graph-game.spec.luau`), while assertion logic and per-case expect counts stay as written. |  |  |  |
| c0649:AC1: `tests/lib/moved` finds each Pickman path as written in today's layout or where f0568 moves it (a `Main` to its entry module), gives nil when neither holds it, raises when both do (a half-moved place), and builds the alias, full name, boot script, script roots, map key, Logic name, stub requires, stand-in place and stub `WaitForChild` that answer both layouts (R1-R11, R14). |  |  |  |
| c0649:AC2: the 39 promoted specs, the 9 place specs, `tests/runtime/structure.luau` and `tests/lib/moved.luau` are exactly the reviewed narrowed texts (exact SHA-256, item ids masked), so no assertion, case or count was dropped or weakened (R12). |  |  |  |
| c0649:AC3: every narrowed spec, and `c0064/runtime`, `c0003/scripts` and `c0063/narrowed`, pass on today's layout. |  |  |  |
| c0649:AC4: the same specs pass on f0568's namespaced layout: a clone of HEAD outside the repository, with `origin/main`'s copy of f0568's `experiments/prototype.patch` applied (or as it is, once f0568 has landed), checked to have the namespaced layout before it runs (R13 through `c0064/runtime`). |  |  |  |
| c0649:AC5: the pickman-test skill lists `moved` among pickman's helpers, tells a spec to find Pickman's paths through `@tests/lib/moved`, and says a half-moved place is an error. |  |  |  |
| c0649:AC6: None. |  |  |  |
| c0649:AC7: None: `structure.luau` runs in a real server only on deploy, and `c0064/runtime` runs it in both built places headlessly (AC3, AC4). |  |  |  |

## Source files

| file | claims |
|---|---|
| pickman/tests/lib/moved.luau |  |
| pickman/tests/runtime/structure.luau |  |
