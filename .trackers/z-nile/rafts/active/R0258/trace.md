# Trace: R0258

Commit: c985b11834e2ea3570c47dc6764cc03832750f41

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0539:P1: The promoted spec `z-nile/tests/acceptance/c0488/done-cas-skip.spec.luau` asserts three times, in its AC4 case, that the done gate runs `--affected --base {forkBase}`, which defect d0535 will stop doing. |  |  |  |
| c0539:S1: The three AC4 assertions accept the done gate command whether or not it carries `--base <forkBase>`, requiring only that it starts with `--affected`, so the spec passes on main today and after d0535 lands. |  |  |  |
| c0539:AC1: z-nile/tests/acceptance/c0488/done-cas-skip.spec.luau |  |  |  |

## Source files

| file | claims |
|---|---|
