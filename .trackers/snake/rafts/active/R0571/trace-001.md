# Trace: R0571

Commit: 3af4a785c08d2ea4514e462f9aa12abc10917078

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0826:P1: Narrow promoted f0213 adapters.spec.luau lines 645-658 mode=arena throw assertion so f0212 can accept arena mode while keeping mode=bogus throwing at lines 630-642 |  |  |  |
| c0826:AC1: `snake/tests/acceptance/f0213/adapters.spec.luau` passes when `Server.start` accepts `mode="arena"` without throwing (`acceptance/arena-allowed.spec.luau`). |  |  |  |
| c0826:AC2: `snake/tests/acceptance/f0213/adapters.spec.luau` still fails when `Server.start` accepts `mode="bogus"` without throwing (`acceptance/bogus-rejected.spec.luau`). |  |  |  |
| c0826:AC3: `snake/tests/acceptance/f0213/adapters.spec.luau` passes in full via `lune run tests/run -- tests/acceptance/f0213/adapters.spec.luau`. |  |  |  |
| c0826:AC4: None. |  |  |  |
| c0826:AC5: None. |  |  |  |

## Source files

| file | claims |
|---|---|
