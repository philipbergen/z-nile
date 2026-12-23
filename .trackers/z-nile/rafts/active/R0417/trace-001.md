# Trace: R0417

Commit: 9503bc1f0e8e43ce622774dd4e9cd3a4e7e030fe

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0647:P1: zn run reports a limit kill apart from the command's own failure (R0319 final-review-001 F10) |  |  |  |
| f0647:AC1: direct SIGXCPU maps to exit 125 while direct exit 1 at >=90% CPU keeps exit 1 with a note |  |  |  |
| f0647:AC2: Rokit shim single-process exit 1 maps to 125, multi-process keeps exit 1 with note, legacy ClassifyExit stays compatible, and EffectiveCPU<=0 never triggers |  |  |  |
| f0647:AC3: wall-clock, own 124, starter-gone, signal, and below-90% exits stay distinct and real Run separates multi-child exit 1 from SIGXCPU |  |  |  |
| f0647:AC4: z-nile/go is gofmt-, vet-, and sigguard-clean and internal/cmd/run and internal/modtest pass |  |  |  |
| f0647:AC5: none |  |  |  |
| f0647:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/run/run.go |  |
| z-nile/go/internal/cmd/run/run_test.go |  |
