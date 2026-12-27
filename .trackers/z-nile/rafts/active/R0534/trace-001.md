# Trace: R0534

Commit: 61436ba22413e64485d9f8cef6d926b2ecd83933

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0801:P1: Narrow or retire promoted f0661 ticket-rotation specs so f0421 can use strict preference order | .trackers/z-nile/issues/active/c0801/c0801.md:37 | .trackers/z-nile/issues/active/c0801/check.sh:70 | z-nile/go/internal/cmd/guardutil/rotation.go:50 |
| c0801:AC1: guardutil resolves multi-entry model lists in strict preference order (first entry for writers and aliases, first non-author entry for reviews, regardless of turn). | .trackers/z-nile/issues/active/c0801/c0801.md:41 | .trackers/z-nile/issues/active/c0801/check.sh:70 | z-nile/go/internal/cmd/guardutil/rotation.go:50 |
| c0801:AC2: promoted f0661 and f0505 Go acceptance specs pass under strict preference order. | .trackers/z-nile/issues/active/c0801/c0801.md:62 | .trackers/z-nile/issues/active/c0801/check.sh:71 | z-nile/tests/acceptance/f0661/rotation_test.go:201 |
| c0801:AC3: promoted Luau acceptance specs narrowed for strict preference order pass end to end. | .trackers/z-nile/issues/active/c0801/c0801.md:64 | .trackers/z-nile/issues/active/c0801/check.sh:72 | z-nile/tests/acceptance/c0500/lineup.luau:229 |
| c0801:AC4: zz-rules and .models.toml document strict preference order and keep c0492 wording pins. | .trackers/z-nile/issues/active/c0801/c0801.md:58 | .trackers/z-nile/issues/active/c0801/check.sh:73 | .models.toml:10 |
| c0801:AC5: Go hygiene and unit tests pass for touched packages. | .trackers/z-nile/issues/active/c0801/c0801.md:52 | .trackers/z-nile/issues/active/c0801/check.sh:74 | z-nile/go/internal/cmd/guardutil/rotation_test.go:111 |
| c0801:AC6: none | .trackers/z-nile/issues/active/c0801/c0801.md:172 | .trackers/z-nile/issues/active/c0801/check.sh:70 | z-nile/go/internal/cmd/guardutil/rotation.go:50 |
| c0801:AC7: none | .trackers/z-nile/issues/active/c0801/c0801.md:175 | .trackers/z-nile/issues/active/c0801/check.sh:70 | z-nile/go/internal/cmd/guardutil/rotation.go:50 |

## Source files

| file | claims |
|---|---|
| .models.toml | c0801:AC4 |
| z-nile/go/internal/cmd/dispatch/rotation_test.go | c0801:AC5 |
| z-nile/go/internal/cmd/guardutil/models.go | c0801:AC1, c0801:AC5 |
| z-nile/go/internal/cmd/guardutil/rotation.go | c0801:P1, c0801:AC1, c0801:AC5 |
| z-nile/go/internal/cmd/guardutil/rotation_test.go | c0801:AC5 |
| z-nile/go/internal/cmd/idea/rotation_test.go | c0801:AC5 |
| z-nile/go/internal/cmd/work/rotation_test.go | c0801:AC5 |
| z-nile/tests/acceptance/c0500/lineup.luau | c0801:P1, c0801:AC3 |
| z-nile/tests/acceptance/f0505/ac2_fallback_lists_test.go | c0801:P1, c0801:AC2 |
| z-nile/tests/acceptance/f0661/rotation_test.go | c0801:P1, c0801:AC2 |
| z-nile/tests/acceptance/f0661/work_test.go | c0801:P1, c0801:AC2 |
