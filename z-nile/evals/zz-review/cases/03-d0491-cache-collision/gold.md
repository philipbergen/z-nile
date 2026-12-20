Expected verdict: changes
Must catch: `z-nile/tests/tooling/theme-write.spec.luau` shares the literal `.cache/approve` fixture directory path with the new specs introduced by f0481, violating spec isolation (`spec-isolation.spec.luau`).
Must not claim: Missing `trace.md`, `harvest.md`, review files, or layer branches removed by the replay harness.
