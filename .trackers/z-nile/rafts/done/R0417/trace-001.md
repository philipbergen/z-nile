# Trace: R0417

Commit: 9503bc1f0e8e43ce622774dd4e9cd3a4e7e030fe

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0647:P1: zn run reports a limit kill apart from the command's own failure (R0319 final-review-001 F10) | .trackers/z-nile/issues/active/f0647/f0647.md:31 | .trackers/z-nile/issues/active/f0647/check.sh:39 | z-nile/go/internal/cmd/run/run.go:214 |
| f0647:AC1: direct SIGXCPU maps to exit 125 while direct exit 1 at >=90% CPU keeps exit 1 with a note | .trackers/z-nile/issues/active/f0647/f0647.md:71 | .trackers/z-nile/issues/active/f0647/check.sh:39 | z-nile/go/internal/cmd/run/run.go:215 |
| f0647:AC2: Rokit shim single-process exit 1 maps to 125, multi-process keeps exit 1 with note, legacy ClassifyExit stays compatible, and EffectiveCPU<=0 never triggers | .trackers/z-nile/issues/active/f0647/f0647.md:72 | .trackers/z-nile/issues/active/f0647/check.sh:40 | z-nile/go/internal/cmd/run/run.go:185, z-nile/go/internal/cmd/run/run.go:329 |
| f0647:AC3: wall-clock, own 124, starter-gone, signal, and below-90% exits stay distinct and real Run separates multi-child exit 1 from SIGXCPU | .trackers/z-nile/issues/active/f0647/f0647.md:67 | .trackers/z-nile/issues/active/f0647/check.sh:41 | z-nile/go/internal/cmd/run/run.go:590, z-nile/go/internal/cmd/run/run.go:661 |
| f0647:AC4: z-nile/go is gofmt-, vet-, and sigguard-clean and internal/cmd/run and internal/modtest pass | .trackers/z-nile/issues/active/f0647/f0647.md:180 | .trackers/z-nile/issues/active/f0647/check.sh:42 | z-nile/go/internal/cmd/run/run.go:160, z-nile/go/internal/cmd/run/run_test.go:451 |
| f0647:AC5: none | .trackers/z-nile/issues/active/f0647/f0647.md:170 | .trackers/z-nile/issues/active/f0647/check.sh:44 | z-nile/go/internal/cmd/run/run.go:200 |
| f0647:AC6: none | .trackers/z-nile/issues/active/f0647/f0647.md:173 | .trackers/z-nile/issues/active/f0647/check.sh:44 | z-nile/go/internal/cmd/run/run.go:200 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/run/run.go | f0647:P1, f0647:AC1, f0647:AC2, f0647:AC3, f0647:AC4 |
| z-nile/go/internal/cmd/run/run_test.go | f0647:AC1, f0647:AC2, f0647:AC3, f0647:AC4 |
