# Trace: R0163

Commit: c6db9ff55b04143c78cc626e0e75102a269a282e

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0479:P1: Running `./zn done` from an interactive agy session is refused when the session runs a model other than the raft's code model or when its transcript cannot be read, preventing a coordinator session on another model from landing a raft without switching models. | z-nile/.tracker/issues/active/c0479/c0479.md:20 | z-nile/tests/tooling/modelguard.spec.luau:108 (cmd.done runs without model verification under any interactive agy session) | z-nile/engine/main.luau:5461 |
| c0479:P2: The repository instructions and tracker rules list `./zn done` among the commands that refuse an interactive agy session on a model mismatch. | z-nile/.tracker/issues/active/c0479/c0479.md:21 | z-nile/tests/tooling/modelguard.spec.luau:91 (AGENTS.md and zz-rules exclude done from guarded interactive agy commands) | z-nile/engine/modelguard.luau:2 |
| c0479:S1: `./zn done` no longer checks the interactive agy session's model or transcript, so an interactive agy session on any model or without a readable transcript runs `./zn done` without a session-model refusal. | z-nile/.tracker/issues/active/c0479/c0479.md:28 | z-nile/tests/tooling/modelguard.spec.luau:71 (omits done from modelguard.ACTIVITY), z-nile/tests/tooling/modelguard.spec.luau:76 (errors if modelguard.check is called with command = 'done') and z-nile/tests/tooling/modelguard.spec.luau:108 (cmd.done runs without model verification under any interactive agy session) | z-nile/engine/main.luau:5461 (cmd.done), z-nile/engine/modelguard.luau:15 (modelguard.ACTIVITY) and z-nile/engine/modelguard.luau:28 (LABEL) |
| c0479:S2: The repository instructions and tracker rules exclude `./zn done` from the commands guarded for an interactive agy session and list only `status <id> preparing`, `status <id> prepared`, `commit`, and `finish`. | z-nile/.tracker/issues/active/c0479/c0479.md:29 | z-nile/tests/tooling/modelguard.spec.luau:91 (AGENTS.md and zz-rules exclude done from guarded interactive agy commands) | z-nile/engine/modelguard.luau:2 (header comment) |
| c0479:AC1: `tests/tooling/modelguard.spec.luau` | z-nile/.tracker/issues/active/c0479/c0479.md:58 | z-nile/.tracker/issues/active/c0479/check.sh:12 (AC1: tests/tooling/modelguard.spec.luau) | z-nile/engine/main.luau:5461, z-nile/engine/modelguard.luau:15 |
| c0479:AC2: None. | z-nile/.tracker/issues/active/c0479/c0479.md:61 (Judged, None) | z-nile/.tracker/issues/active/c0479/check.sh:12 (vacuous: empty Judged list) | z-nile/engine/modelguard.luau:15 (vacuous: no code implements an empty list) |
| c0479:AC3: None. | z-nile/.tracker/issues/active/c0479/c0479.md:64 (Observed, None) | z-nile/.tracker/issues/active/c0479/check.sh:12 (vacuous: empty Observed list) | z-nile/engine/modelguard.luau:15 (vacuous: no code implements an empty list) |

## Source files

| file | claims |
|---|---|
| z-nile/engine/main.luau | c0479:P1, c0479:S1, c0479:AC1 |
| z-nile/engine/modelguard.luau | c0479:P2, c0479:S1, c0479:S2, c0479:AC1 |
