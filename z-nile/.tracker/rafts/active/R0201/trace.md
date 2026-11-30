# Trace: R0201

Commit: fac84efa88435056be4787ea5ebaa42b7d7d1eef

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0468:P1: Seven promoted acceptance specs assert the retired mandatory raft pull-request stage, preventing the feature that retires that stage from landing cleanly without modifying promoted specs during feature execution. | z-nile/.tracker/issues/active/c0468/c0468.md:30 and z-nile/.tracker/issues/active/c0468/c0468.md:32-64 | z-nile/.tracker/issues/active/c0468/check.sh:15, z-nile/.tracker/issues/active/c0468/check.sh:19 and z-nile/.tracker/issues/active/c0468/check.sh:47 | none |
| c0468:S1: The seven promoted acceptance specs are narrowed by removing assertions pinning the mandatory raft stage while preserving their other coverage, allowing them to pass both before and after the stage is retired. | z-nile/.tracker/issues/active/c0468/c0468.md:32-64 and z-nile/.tracker/issues/active/c0468/c0468.md:122-129 | z-nile/.tracker/issues/active/c0468/check.sh:15, z-nile/.tracker/issues/active/c0468/check.sh:19 and z-nile/.tracker/issues/active/c0468/check.sh:47 | none |
| c0468:AC1: the seven promoted acceptance specs equal their merge base with origin's main plus exactly the reviewed c0468 narrowing hunks, byte for byte, and an already-narrowed or moved base is refused. | z-nile/.tracker/issues/active/c0468/c0468.md:32-64 and z-nile/.tracker/issues/active/c0468/c0468.md:148 | z-nile/.tracker/issues/active/c0468/check.sh:15 | none |
| c0468:AC2: no promoted acceptance spec is deleted and no engine or skill file is modified against the merge base with origin's main. | z-nile/.tracker/issues/active/c0468/c0468.md:67 and z-nile/.tracker/issues/active/c0468/c0468.md:149 | z-nile/.tracker/issues/active/c0468/check.sh:19 | none |
| c0468:AC3: all seven narrowed promoted acceptance specs pass (once, parallel, ~78 s). | z-nile/.tracker/issues/active/c0468/c0468.md:100-111 and z-nile/.tracker/issues/active/c0468/c0468.md:150 | z-nile/.tracker/issues/active/c0468/check.sh:47 | none |
| c0468:AC4: none | z-nile/.tracker/issues/active/c0468/c0468.md:153 | z-nile/.tracker/issues/active/c0468/check.sh:57 | none |
| c0468:AC5: none | z-nile/.tracker/issues/active/c0468/c0468.md:156 | z-nile/.tracker/issues/active/c0468/check.sh:57 | none |

## Source files

| file | claims |
|---|---|
