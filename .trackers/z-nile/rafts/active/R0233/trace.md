# Trace: R0233

Commit: c4969def4334b5ad7cd4a3e84b5767129dcebc49

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0502:P1: Four promoted acceptance specs (`z-nile/tests/acceptance/f0399/land.spec.luau`, `z-nile/tests/acceptance/f0399/docs.spec.luau`, `z-nile/tests/acceptance/f0464/single.spec.luau`, and `z-nile/tests/acceptance/f0472/guards.spec.luau`) pin `ready` accepting unapproved or guess-changed normal/risky tickets outside dispatch. |  |  |  |
| c0502:S1: Update those four spec files to remove assertions that `ready` accepts unapproved or guess-changed normal/risky tickets outside dispatch and to use approved or `easy` fixtures where `ready` is exercised, keeping all four specs passing on the current codebase. |  |  |  |
| c0502:AC1: the four narrowed promoted acceptance specs equal their merge base with origin's main plus exactly the reviewed c0502 hunks, byte for byte, and a partial or drifted base is refused. |  |  |  |
| c0502:AC2: no promoted acceptance spec is deleted and no engine, Go wrapper, skill (outside lessons/), README, AGENTS.md, or unrelated promoted spec is modified against the merge base with origin's main. |  |  |  |
| c0502:AC3: all four narrowed promoted acceptance specs, spec-isolation, and z-nile architecture meta spec pass on the current codebase. |  |  |  |
| c0502:AC4: none |  |  |  |
| c0502:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
