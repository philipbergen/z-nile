# Trace: R0591

Commit: b6c35d8dcaafa2bb477e4d0cb7d3410eeb706777

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0835:P1: Narrow promoted specs c0522/cmd-dispatch.spec.luau, c0523/cmd-dispatch.spec.luau, and c0547/cmd-dispatch.spec.luau to test only commands that remain refused in a host repository after f0427 expands allowedInAHost |  |  |  |
| c0835:AC1: `c0522/cmd-dispatch.spec.luau`, `c0523/cmd-dispatch.spec.luau`, and `c0547/cmd-dispatch.spec.luau` match their whole-file narrowed pins (keeping only `3`, `9`, and `8` refused commands respectively), with owner `check.sh` links intact and zero undeclared promoted-spec or runtime edits. |  |  |  |
| c0835:AC2: The three narrowed `cmd-dispatch.spec.luau` specs pass under `ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0522/cmd-dispatch.spec.luau tests/acceptance/c0523/cmd-dispatch.spec.luau tests/acceptance/c0547/cmd-dispatch.spec.luau`. |  |  |  |

## Source files

| file | claims |
|---|---|
