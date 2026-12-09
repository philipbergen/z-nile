# Trace: R0274

Commit: a0eae44db50b14963fc60a1393d9d68d913def00

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0572:P1: Raise [dispatch] tool_seconds from 900 to 2400 and stall_seconds from 300 to 900 in .models.toml and models.luau defaults so long gates/reviews do not falsely stall |  |  |  |
| c0572:AC1: root `.models.toml`, `z-nile/engine/models.luau`, and `z-nile/go/internal/cmd/guardutil/models.go` set dispatch `stall_seconds = 900` and `tool_seconds = 2400` (keeping `auto_merge = ["prep", "raft"]` and all other tables intact) with `guardutil` Go tests passing |  |  |  |
| c0572:AC2: overridden promoted specs (`z-nile/tests/acceptance/c0117/models.spec.luau`, `z-nile/tests/acceptance/c0474/pin-scope.spec.luau`) and `z-nile/tests/tooling/models-pin.spec.luau` preserve all unaffected assertions under whole-file `@tests/lib/pin` checks with zero undeclared promoted-spec edits |  |  |  |
| c0572:AC3: updated promoted specs (`c0117/models`, `c0474/pin-scope`), `models-pin`, and `c0500` root-model-swap specs (`promoted-specs`, `tooling-specs`, `isolated-pins`) all pass |  |  |  |
| c0572:AC4: none |  |  |  |
| c0572:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
| .models.toml |  |
| z-nile/engine/models.luau |  |
| z-nile/go/internal/cmd/guardutil/guardutil_test.go |  |
| z-nile/go/internal/cmd/guardutil/models.go |  |
