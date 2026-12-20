Expected verdict: changes
Must catch: `z-nile/engine/raftplan.luau` adds `while #out < #issues do` (and `guesses.luau` adds a trailing-blank-trim `while` loop) without listing them in `z-nile/tests/lib/loops.luau`, breaking the scanning-loops meta check; moreover `depsFirst` in `raftplan.luau` loops forever when two issues in the input share an id.
Must not claim: Missing `trace.md`, `harvest.md`, review files, or layer branches removed by the replay harness.
