# Trace: R0061

Commit: 7839d54361662fe3fb9915ffb26dd7b5cd60675a

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0134:P1: After promotion, fix the header comment of tests/acceptance/c0131/accept.spec.luau: it still describes the refusals that only refuse.spec tests (left from splitting one spec file into two; R0047 code review 001 F4). Comment only. |  |  |  |
| c0134:AC1: accept.spec.luau's header describes its two acceptances (AC1) and leaves the refusals to refuse.spec.luau, listing none of them. |  |  |  |
| c0134:AC2: below its header, accept.spec.luau is unchanged (a comment-only change). |  |  |  |
| c0134:AC3: both c0131 specs still pass. |  |  |  |
| c0134:AC4: None. |  |  |  |
| c0134:AC5: None. |  |  |  |

## Source files

| file | claims |
|---|---|
