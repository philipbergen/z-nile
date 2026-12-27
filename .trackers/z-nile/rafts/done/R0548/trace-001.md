# Trace: R0548

Commit: 7b21654726aaea6ae2cd10bd991ae298267f054d

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0802:P1: Add session-level --prefer model preference ordering and mismatch prompt to zn work | .trackers/z-nile/issues/active/f0802/f0802.md:41 | .trackers/z-nile/issues/active/f0802/check.sh:48 (`TestF0802AC3_WorkPreferCLIAndMismatchPrompt`) | z-nile/go/internal/cmd/work/cmd.go:523 |
| f0802:AC1: PreferOrder and MatchesPrefer stably reorder lists by exact ID or family without mutating entries | .trackers/z-nile/issues/active/f0802/f0802.md:51 | .trackers/z-nile/issues/active/f0802/check.sh:46 (`TestF0802AC1_PreferOrderAndCatalogResolution`) | z-nile/go/internal/cmd/guardutil/prefer.go:18 |
| f0802:AC2: preferred resolution preserves c0801 defaults, explicit exclusivity, review safety, and non-delegated checks | .trackers/z-nile/issues/active/f0802/f0802.md:53 | .trackers/z-nile/issues/active/f0802/check.sh:47 (`TestF0802AC2_PreferredResolutionAndReviewSafety`) | z-nile/go/internal/cmd/guardutil/prefer.go:67 |
| f0802:AC3: zn work and zn work next validate --prefer/ZN_PREFER, emit mismatch prompt and unmatched notice, wait on mismatch, and leave .models.toml unchanged | .trackers/z-nile/issues/active/f0802/f0802.md:54 | .trackers/z-nile/issues/active/f0802/check.sh:48 (`TestF0802AC3_WorkPreferCLIAndMismatchPrompt`) | z-nile/go/internal/cmd/work/workerlive.go:165 |
| f0802:AC4: Go hygiene and guardutil, work, and porttest suites pass | .trackers/z-nile/issues/active/f0802/f0802.md:60 | .trackers/z-nile/issues/active/f0802/check.sh:49 (`hygiene_and_tests`) | z-nile/go/cmd/zn/main.go:178 |
| f0802:AC5: None. | .trackers/z-nile/issues/active/f0802/f0802.md:186 | .trackers/z-nile/issues/active/f0802/check.sh:49 | z-nile/go/internal/cmd/guardutil/prefer.go:18 |
| f0802:AC6: None. | .trackers/z-nile/issues/active/f0802/f0802.md:189 | .trackers/z-nile/issues/active/f0802/check.sh:49 | z-nile/go/internal/cmd/guardutil/prefer.go:18 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go | f0802:P1, f0802:AC4 |
| z-nile/go/internal/cmd/guardutil/models.go | f0802:P1, f0802:AC2 |
| z-nile/go/internal/cmd/guardutil/prefer.go | f0802:P1, f0802:AC1, f0802:AC2 |
| z-nile/go/internal/cmd/guardutil/prefer_test.go | f0802:AC1, f0802:AC2, f0802:AC4 |
| z-nile/go/internal/cmd/work/cmd.go | f0802:P1, f0802:AC3, f0802:AC4 |
| z-nile/go/internal/cmd/work/prefer_test.go | f0802:AC3, f0802:AC4 |
| z-nile/go/internal/cmd/work/workcan.go | f0802:P1, f0802:AC2, f0802:AC3 |
| z-nile/go/internal/cmd/work/workerlive.go | f0802:P1, f0802:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-work__nothing-ready.txt | f0802:AC4 |
