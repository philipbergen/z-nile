# Trace: R0537

Commit: 1391865508fc9a4feb5f6ad33ec3cdfb13311cc6

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0806:P1: Allow optional offers key in [clis.agy] in c0494 lineup-invariants.spec.luau and update f0661 digest pin |  |  |  |
| c0806:AC1: `agy-config` in `z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau` accepts `[clis.agy]` with a valid optional `offers = [...]` list alongside all five required keys (`heavy`, `light`, `review`, `ultra`, `xlight`), and still accepts `[clis.agy]` without `offers`. |  |  |  |
| c0806:AC2: `agy-config` in `z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau` still fails when a required key (`ultra`) is missing (with `offers` present) and fails when an unknown key is present in `[clis.agy]`. |  |  |  |
| c0806:AC3: `z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau` and unmodified `z-nile/tests/acceptance/f0661/narrowed.spec.luau` both pass under `env ZN_LUAU_SPECS=run lune run tests/run`. |  |  |  |
| c0806:AC4: None. |  |  |  |
| c0806:AC5: None. |  |  |  |

## Source files

| file | claims |
|---|---|
