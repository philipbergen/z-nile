# Trace: R0540

Commit: 1ceb4a73612e4c4f6610d5b9c84b49e5ef6f83cc

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0800:P1: Normalize trailing bracket context markers in IdentityOf/IsModelID and compare legacy roles author without effort |  |  |  |
| c0800:AC1: `guardutil.IdentityOf` and `guardutil.SameModel` strip exactly one trailing `[A-Za-z0-9._-]+` bracket context marker before `-fast` and `-<effort>` stripping and leave stacked (`[1m][2m]` retaining `[1m]`), empty, bare, non-trailing, and invalid markers unstripped. |  |  |  |
| c0800:AC2: `guardutil.IsModelID` and `deliveryutil.IsModelID` both accept zero or one trailing `[A-Za-z0-9._-]+` bracket context marker and reject empty, bare, stacked, non-trailing, nested, unclosed, and invalid bracket markers. |  |  |  |
| c0800:AC3: Legacy `[roles.*]` author comparisons in `guardutil` (`ResolveActivity` and `ResolveReviewAt`) match model identity without effort or one trailing bracket marker via `SameModel`, preserving the full author ID in `Spec.Writer`. |  |  |  |
| c0800:AC4: `guardutil` and `deliveryutil` Go unit test suites pass cleanly (including the new unit tests). |  |  |  |
| c0800:AC5: none |  |  |  |
| c0800:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/recording.go |  |
| z-nile/go/internal/cmd/guardutil/env.go |  |
| z-nile/go/internal/cmd/guardutil/guardutil_test.go |  |
| z-nile/go/internal/cmd/guardutil/models.go |  |
