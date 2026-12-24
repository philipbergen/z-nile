# Trace: R0462

Commit: d1d07b4b9e9495356fb358f6de3560269f414cac

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0763:P1: Fix drifted c0547 promoted Luau specs blocking R0377 |  |  |  |
| c0763:AC1: `parity-cmds.spec.luau` `c0010.md` fixture includes a non-empty `Simpler:` line under `## Steelman` and keeps every `c0010.md:<N>` trace reference pointing to `Details.` |  |  |  |
| c0763:AC2: `cmd-dispatch.spec.luau` isolates `bareRepo` via `ZN_LAUNCHER_TOP`, moves `stack` from `readOnlyCmds` to `guardedCmds` per `f0602`, adds a non-empty `Simpler:` line under `## Steelman` to `seedLocalFixture`'s `c0010.md`, and passes `TestC0547DispatchAcceptance` under an ancestor `.trackers/` directory |  |  |  |
| c0763:AC3: `parity-cmds.spec.luau` and `cmd-dispatch.spec.luau` pass under `ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0547/parity-cmds.spec.luau tests/acceptance/c0547/cmd-dispatch.spec.luau` |  |  |  |

## Source files

| file | claims |
|---|---|
