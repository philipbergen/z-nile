# Trace: R0540

Commit: 1ceb4a73612e4c4f6610d5b9c84b49e5ef6f83cc

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0800:P1: Normalize trailing bracket context markers in IdentityOf/IsModelID and compare legacy roles author without effort | .trackers/z-nile/issues/active/c0800/c0800.md:38 | .trackers/z-nile/issues/active/c0800/check.sh:55 | z-nile/go/internal/cmd/guardutil/models.go:261 |
| c0800:AC1: `guardutil.IdentityOf` and `guardutil.SameModel` strip exactly one trailing `[A-Za-z0-9._-]+` bracket context marker before `-fast` and `-<effort>` stripping and leave stacked (`[1m][2m]` retaining `[1m]`), empty, bare, non-trailing, and invalid markers unstripped. | .trackers/z-nile/issues/active/c0800/c0800.md:51 | .trackers/z-nile/issues/active/c0800/check.sh:55 | z-nile/go/internal/cmd/guardutil/models.go:261 |
| c0800:AC2: `guardutil.IsModelID` and `deliveryutil.IsModelID` both accept zero or one trailing `[A-Za-z0-9._-]+` bracket context marker and reject empty, bare, stacked, non-trailing, nested, unclosed, and invalid bracket markers. | .trackers/z-nile/issues/active/c0800/c0800.md:41 | .trackers/z-nile/issues/active/c0800/check.sh:57 | z-nile/go/internal/cmd/guardutil/env.go:112 |
| c0800:AC3: Legacy `[roles.*]` author comparisons in `guardutil` (`ResolveActivity` and `ResolveReviewAt`) match model identity without effort or one trailing bracket marker via `SameModel`, preserving the full author ID in `Spec.Writer`. | .trackers/z-nile/issues/active/c0800/c0800.md:62 | .trackers/z-nile/issues/active/c0800/check.sh:59 | z-nile/go/internal/cmd/guardutil/models.go:1842 |
| c0800:AC4: `guardutil` and `deliveryutil` Go unit test suites pass cleanly (including the new unit tests). | .trackers/z-nile/issues/active/c0800/c0800.md:66 | .trackers/z-nile/issues/active/c0800/check.sh:61 | z-nile/go/internal/cmd/guardutil/guardutil_test.go:1046 |
| c0800:AC5: none | .trackers/z-nile/issues/active/c0800/c0800.md:141 | .trackers/z-nile/issues/active/c0800/check.sh:61 | z-nile/go/internal/cmd/guardutil/models.go:261 |
| c0800:AC6: none | .trackers/z-nile/issues/active/c0800/c0800.md:144 | .trackers/z-nile/issues/active/c0800/check.sh:61 | z-nile/go/internal/cmd/guardutil/models.go:261 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go | c0800:AC2, c0800:AC4 |
| z-nile/go/internal/cmd/deliveryutil/recording.go | c0800:P1, c0800:AC2 |
| z-nile/go/internal/cmd/guardutil/env.go | c0800:P1, c0800:AC1, c0800:AC2 |
| z-nile/go/internal/cmd/guardutil/guardutil_test.go | c0800:AC1, c0800:AC2, c0800:AC3, c0800:AC4 |
| z-nile/go/internal/cmd/guardutil/models.go | c0800:P1, c0800:AC1, c0800:AC3 |
