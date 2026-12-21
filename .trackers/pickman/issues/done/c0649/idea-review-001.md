# Idea review 001

## Findings

- F1: The Problem cuts captured scope and does not say which files it means. c0649's captured Problem, and f0568's list of work for c0649, include the `pickman/tests/place/*.spec.luau` specs and `pickman/tests/runtime/structure.luau`. This text says only "acceptance specs", so a reader could call the Solution met while those still fail on the namespaced layout. It also calls the specs "narrowed" before they have been narrowed, so the reader cannot tell which set "pass only on today's main layout" is about.
- F2: The Non-goal and Solution clause that leaves "assertions and expect counts" unchanged cannot hold as written. `c0150/narrowed.spec.luau` and `c0159/narrowed.spec.luau` assert SHA-256 digests of other spec files, including `f0101/place.spec.luau` and `f0102/place.spec.luau`, which are on c0649's list to narrow. Editing those files means changing the expected digest values. `c0041/graph-game.spec.luau` also asserts the literal `ReplicatedStorage/Shared` mapping. The fence needs to say which expected values may change, such as digest pins and layout-derived paths, while behavioral checks and per-case expect counts stay fixed.

## Verdict

revise
