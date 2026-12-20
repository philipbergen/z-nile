# Trace: R0386

Commit: beb5695399fe2d465b2c10cfbb0b3720927cf82b

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0721:P1: Invoke compiled zn without ZN_LAUNCHER_TOP in c0585/monitor.spec.luau and update c0599/c0585-narrow.spec.luau pin |  |  |  |
| c0721:AC1: `runWait` invokes compiled `zn` directly without `ZN_LAUNCHER_TOP` in an in-repo fixture (passing all six `c0585/monitor.spec.luau` post-`f0598` cases with `.trackers/next` seeded and clean `git status --short`). |  |  |  |
| c0721:AC2: `c0599/c0585-narrow.spec.luau` `MON_HUNKS` reconstructs `c0585/monitor.spec.luau` byte-for-byte from the pre-`c0599` base commit (`6b6d577573eadcc58d77525e22f81c0394927f07`). |  |  |  |
| c0721:AC3: Only `c0585/monitor.spec.luau` and `c0599/c0585-narrow.spec.luau` change; `zn`, `z-nile/go/`, `AGENTS.md`, `z-nile/skills/`, and all other promoted acceptance specs stay untouched. |  |  |  |
| c0721:AC4: Live `tests/acceptance/c0585/monitor.spec.luau`, `tests/acceptance/c0599/c0585-narrow.spec.luau`, `tests/acceptance/c0599/scope.spec.luau`, and `tests/acceptance/c0524/overrides-guard.spec.luau` pass under `ZN_LUAU_SPECS=run lune run tests/run`. |  |  |  |
| c0721:AC5: none |  |  |  |
| c0721:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
