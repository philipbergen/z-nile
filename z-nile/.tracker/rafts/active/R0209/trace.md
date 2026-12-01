# Trace: R0209

Commit: 059ab4f4eb6f25537e4c38375b7473217c04b6c5

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0469:P1: Cases AC7 and AC9 in promoted acceptance spec `z-nile/tests/acceptance/c0458/walk.spec.luau` pin the issue-level `rafting` action of `./zn work next` (and AC7's unsized `fix` action), which fails when f0464 retires the raft pull-request stage. |  |  |  |
| c0469:S1: Narrow the action assertions in `z-nile/tests/acceptance/c0458/walk.spec.luau` cases AC7 and AC9 to accept replacement action `ready` alongside `rafting` while preserving all other assertions, allowing the spec to pass before and after f0464. |  |  |  |
| c0469:AC1: z-nile/tests/acceptance/c0458/walk.spec.luau equals its merge base with origin's main plus exactly the reviewed c0469 narrowing hunks in cases AC7 and AC9, byte for byte, and an already-narrowed or moved base is refused. |  |  |  |
| c0469:AC2: no promoted acceptance spec is deleted and no engine or skill file is modified against the merge base with origin's main. |  |  |  |
| c0469:AC3: z-nile/tests/acceptance/c0458/walk.spec.luau passes. |  |  |  |
| c0469:AC4: none |  |  |  |
| c0469:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
