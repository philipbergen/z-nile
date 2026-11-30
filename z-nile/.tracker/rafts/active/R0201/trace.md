# Trace: R0201

Commit: fac84efa88435056be4787ea5ebaa42b7d7d1eef

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0468:P1: Seven promoted acceptance specs assert the retired mandatory raft pull-request stage, preventing the feature that retires that stage from landing cleanly without modifying promoted specs during feature execution. |  |  |  |
| c0468:S1: The seven promoted acceptance specs are narrowed by removing assertions pinning the mandatory raft stage while preserving their other coverage, allowing them to pass both before and after the stage is retired. |  |  |  |
| c0468:AC1: the seven promoted acceptance specs equal their merge base with origin's main plus exactly the reviewed c0468 narrowing hunks, byte for byte, and an already-narrowed or moved base is refused. |  |  |  |
| c0468:AC2: no promoted acceptance spec is deleted and no engine or skill file is modified against the merge base with origin's main. |  |  |  |
| c0468:AC3: all seven narrowed promoted acceptance specs pass (once, parallel, ~78 s). |  |  |  |
| c0468:AC4: none |  |  |  |
| c0468:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
