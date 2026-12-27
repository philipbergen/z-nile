# Trace: R0534

Commit: 61436ba22413e64485d9f8cef6d926b2ecd83933

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0801:P1: Narrow or retire promoted f0661 ticket-rotation specs so f0421 can use strict preference order |  |  |  |
| c0801:AC1: guardutil resolves multi-entry model lists in strict preference order (first entry for writers and aliases, first non-author entry for reviews, regardless of turn). |  |  |  |
| c0801:AC2: promoted f0661 and f0505 Go acceptance specs pass under strict preference order. |  |  |  |
| c0801:AC3: promoted Luau acceptance specs narrowed for strict preference order pass end to end. |  |  |  |
| c0801:AC4: zz-rules and .models.toml document strict preference order and keep c0492 wording pins. |  |  |  |
| c0801:AC5: Go hygiene and unit tests pass for touched packages. |  |  |  |
| c0801:AC6: none |  |  |  |
| c0801:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| .models.toml |  |
| z-nile/go/internal/cmd/dispatch/rotation_test.go |  |
| z-nile/go/internal/cmd/guardutil/models.go |  |
| z-nile/go/internal/cmd/guardutil/rotation.go |  |
| z-nile/go/internal/cmd/guardutil/rotation_test.go |  |
| z-nile/go/internal/cmd/idea/rotation_test.go |  |
| z-nile/go/internal/cmd/work/rotation_test.go |  |
| z-nile/tests/acceptance/c0500/lineup.luau |  |
| z-nile/tests/acceptance/f0505/ac2_fallback_lists_test.go |  |
| z-nile/tests/acceptance/f0661/rotation_test.go |  |
| z-nile/tests/acceptance/f0661/work_test.go |  |
