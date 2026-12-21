# Trace: R0333

Commit: 9e5c1eb92c290196c3c3508c72df94eb3f895c31

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0649:P1: The 39 acceptance specs named under c0649 in f0568's Overrides line, the 9 `pickman/tests/place/*.spec.luau` specs and `pickman/tests/runtime/structure.luau` hard-code today's main layout paths, so they fail on f0568's namespaced Pickman layout. | `.trackers/pickman/issues/active/c0649/c0649.md:41` | `.trackers/pickman/issues/active/c0649/check.sh:104-105` | `pickman/tests/lib/moved.luau:1-244`, `pickman/tests/runtime/structure.luau:8-20` |
| c0649:S1: Each of those specs resolves its paths through a shared helper that tries the legacy location first and then the f0568 namespaced one, so every behavioral check passes on both layouts; the only expected values edited are SHA-256 digest pins that name a changed spec file and layout-derived path literals (such as the `ReplicatedStorage/Shared` mapping in `c0041/graph-game.spec.luau`), while assertion logic and per-case expect counts stay as written. | `.trackers/pickman/issues/active/c0649/c0649.md:49-72` | `.trackers/pickman/issues/active/c0649/acceptance/narrowed.spec.luau:245` (`each narrowed file is exactly the reviewed text`) | `pickman/tests/lib/moved.luau:1-244`, `pickman/tests/runtime/structure.luau:8-20` |
| c0649:AC1: `tests/lib/moved` finds each Pickman path as written in today's layout or where f0568 moves it (a `Main` to its entry module), gives nil when neither holds it, raises when both do (a half-moved place), and builds the alias, boot script, script roots (dot-terminated), map key, Logic name, stub requires, stand-in place and layout-bound stub `WaitForChild` (R1-R11, R14). | `.trackers/pickman/issues/active/c0649/c0649.md:49-64,81-94` | `.trackers/pickman/issues/active/c0649/acceptance/moved.spec.luau:109` (`finds a path as written on today's tree, and says where it found it`) | `pickman/tests/lib/moved.luau:1-244` |
| c0649:AC2: the 39 promoted specs, the 9 place specs, `tests/runtime/structure.luau` and `tests/lib/moved.luau` are exactly the reviewed narrowed texts (exact SHA-256, item ids masked), so no assertion, case or count was dropped or weakened (R12). | `.trackers/pickman/issues/active/c0649/c0649.md:65-72,92` | `.trackers/pickman/issues/active/c0649/acceptance/narrowed.spec.luau:245` (`each narrowed file is exactly the reviewed text`) | `pickman/tests/lib/moved.luau:1-244`, `pickman/tests/runtime/structure.luau:1-28` |
| c0649:AC3: every narrowed spec, and `c0064/runtime`, `c0003/scripts` and `c0063/narrowed`, pass on today's layout. | `.trackers/pickman/issues/active/c0649/c0649.md:65-72,185` | `.trackers/pickman/issues/active/c0649/check.sh:104` | `pickman/tests/lib/moved.luau:1-244`, `pickman/tests/runtime/structure.luau:8-20` |
| c0649:AC4: the same specs pass on f0568's namespaced layout: a clone of HEAD outside the repository, with `origin/main`'s copy of f0568's `experiments/prototype.patch` applied (or as it is, once f0568 has landed), checked to have the namespaced layout before it runs (R13 through `c0064/runtime`). | `.trackers/pickman/issues/active/c0649/c0649.md:72,93,185` | `.trackers/pickman/issues/active/c0649/check.sh:105` | `pickman/tests/lib/moved.luau:1-244`, `pickman/tests/runtime/structure.luau:8-20` |
| c0649:AC5: the pickman-test skill lists `moved` among pickman's helpers, tells a spec to find Pickman's paths through `@tests/lib/moved`, and says a half-moved place is an error. | `.trackers/pickman/issues/active/c0649/c0649.md:73` | `.trackers/pickman/issues/active/c0649/check.sh:108` | `pickman/tests/lib/moved.luau:1` |
| c0649:AC6: None. | `.trackers/pickman/issues/active/c0649/c0649.md:211-212` | `.trackers/pickman/issues/active/c0649/check.sh:102-108` | `pickman/tests/lib/moved.luau:1` |
| c0649:AC7: None: `structure.luau` runs in a real server only on deploy, and `c0064/runtime` runs it in both built places headlessly (AC3, AC4). | `.trackers/pickman/issues/active/c0649/c0649.md:214-215` | `.trackers/pickman/issues/active/c0649/check.sh:104-105` | `pickman/tests/runtime/structure.luau:1-28` |

## Source files

| file | claims |
|---|---|
| pickman/tests/lib/moved.luau | c0649:P1, c0649:S1, c0649:AC1, c0649:AC2, c0649:AC3, c0649:AC4 |
| pickman/tests/runtime/structure.luau | c0649:AC2, c0649:AC3, c0649:AC4, c0649:AC7 |
