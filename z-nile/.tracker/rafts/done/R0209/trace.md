# Trace: R0209

Commit: 105db8cfbf8d4f62a78b6e87bcd6ec1109e15fd2

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0469:P1: Cases AC7 and AC9 in promoted acceptance spec `z-nile/tests/acceptance/c0458/walk.spec.luau` pin the issue-level `rafting` action of `./zn work next` (and AC7's unsized `fix` action), which fails when f0464 retires the raft pull-request stage. | z-nile/.tracker/issues/active/c0469/c0469.md:30 and z-nile/.tracker/issues/active/c0469/c0469.md:32-43 | z-nile/.tracker/issues/active/c0469/check.sh:15, z-nile/.tracker/issues/active/c0469/check.sh:19 and z-nile/.tracker/issues/active/c0469/check.sh:44 (pins and runs narrowed cases AC7 and AC9 in c0458 walk.spec.luau) | none |
| c0469:S1: Narrow the action assertions in `z-nile/tests/acceptance/c0458/walk.spec.luau` cases AC7 and AC9 to accept replacement action `ready` alongside `rafting` while preserving all other assertions, allowing the spec to pass before and after f0464. | z-nile/.tracker/issues/active/c0469/c0469.md:32-43 and z-nile/.tracker/issues/active/c0469/c0469.md:86-87 | z-nile/.tracker/issues/active/c0469/check.sh:15, z-nile/.tracker/issues/active/c0469/check.sh:19 and z-nile/.tracker/issues/active/c0469/check.sh:44 (pins and runs narrowed cases AC7 and AC9 in c0458 walk.spec.luau) | none |
| c0469:AC1: z-nile/tests/acceptance/c0458/walk.spec.luau equals its merge base with origin's main plus exactly the reviewed c0469 narrowing hunks in cases AC7 and AC9, byte for byte, and an already-narrowed or moved base is refused. | z-nile/.tracker/issues/active/c0469/c0469.md:32-43 and z-nile/.tracker/issues/active/c0469/c0469.md:98 | z-nile/.tracker/issues/active/c0469/check.sh:15 (sha256-pinned acceptance/narrow.py checking cases AC7 and AC9 in c0458 walk.spec.luau) | none |
| c0469:AC2: no promoted acceptance spec is deleted and no engine or skill file is modified against the merge base with origin's main. | z-nile/.tracker/issues/active/c0469/c0469.md:46 and z-nile/.tracker/issues/active/c0469/c0469.md:99 | z-nile/.tracker/issues/active/c0469/check.sh:19 | none |
| c0469:AC3: z-nile/tests/acceptance/c0458/walk.spec.luau passes. | z-nile/.tracker/issues/active/c0469/c0469.md:46, z-nile/.tracker/issues/active/c0469/c0469.md:70-75 and z-nile/.tracker/issues/active/c0469/c0469.md:100 | z-nile/.tracker/issues/active/c0469/check.sh:44 (runs c0458 walk.spec.luau including narrowed cases AC7 and AC9) | none |
| c0469:AC4: none | z-nile/.tracker/issues/active/c0469/c0469.md:103 (vacuous: empty Judged section, not a criterion; the tool derives a claim from "none") | z-nile/.tracker/issues/active/c0469/check.sh:47 (vacuous: empty Judged list, not a criterion; cites finish because the tool requires a check.sh command line) | none |
| c0469:AC5: none | z-nile/.tracker/issues/active/c0469/c0469.md:106 (vacuous: empty Observed section, not a criterion; the tool derives a claim from "none") | z-nile/.tracker/issues/active/c0469/check.sh:47 (vacuous: empty Observed list, not a criterion; cites finish because the tool requires a check.sh command line) | none |

## Source files

| file | claims |
|---|---|

No non-test source files changed. Changed promoted acceptance spec (classified as a test by `watch.sourceOf`, so omitted from the Source files table): `z-nile/tests/acceptance/c0458/walk.spec.luau` (lines 148-154 in case AC7 and lines 255-256 in case AC9), serving `c0469:P1`, `c0469:S1`, `c0469:AC1`, and `c0469:AC3`.
