# Trace: R0433

Commit: 17500dc57b1bd6b56422cb0a3aa15cee63d4032c

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0505:P1: `./zn dispatch` currently stops and fails whenever a CLI hits quota, with no `.models.toml` configuration to opt into automatic fallthrough or specify an ordered fallback list. | .trackers/z-nile/issues/active/f0505/f0505.md:42 | .trackers/z-nile/issues/active/f0505/check.sh:53 | z-nile/go/internal/cmd/guardutil/models.go:2312 |
| f0505:S1: Add a global boolean switch in `[dispatch]` to enable or disable automatic quota fallthrough, defaulting to off when unset even if a fallback list is configured. | .trackers/z-nile/issues/active/f0505/f0505.md:22 | .trackers/z-nile/issues/active/f0505/check.sh:51 | z-nile/go/internal/cmd/guardutil/models.go:918 |
| f0505:S2: Add an ordered list of fallback CLIs/models configurable globally in `[dispatch]` and overridable per activity in `[activities.*]`, where an activity's list replaces the global list. | .trackers/z-nile/issues/active/f0505/f0505.md:70 | .trackers/z-nile/issues/active/f0505/check.sh:52 | z-nile/go/internal/cmd/guardutil/models.go:799 |
| f0505:S3: When fallthrough is disabled or the effective fallback list is empty or exhausted, `./zn dispatch` stops and fails on quota as it currently does. | .trackers/z-nile/issues/active/f0505/f0505.md:96 | .trackers/z-nile/issues/active/f0505/check.sh:53 | z-nile/go/internal/cmd/guardutil/models.go:2317 |
| f0505:S4: When fallthrough is enabled, `./zn dispatch` tries each CLI/model in the effective fallback list in order on quota failure and records each attempt's own actor and spend. | .trackers/z-nile/issues/active/f0505/f0505.md:108 | .trackers/z-nile/issues/active/f0505/check.sh:53 | z-nile/go/internal/cmd/guardutil/models.go:2348 |
| f0505:AC1: `dispatch.fallthrough` defaults to `true` when unset, disables all fallback when `false`, stacks across layers, and refuses invalid values. | .trackers/z-nile/issues/active/f0505/f0505.md:83 | .trackers/z-nile/issues/active/f0505/check.sh:51 | z-nile/go/internal/cmd/guardutil/models.go:1171 |
| f0505:AC2: `dispatch.fallbacks` and `activities.<act>.fallbacks` validate CLI lists, stack cleanly, replace global lists, support empty `[]`, preserve alias/rotation/review rules, and leave legacy roles unchanged. | .trackers/z-nile/issues/active/f0505/f0505.md:84 | .trackers/z-nile/issues/active/f0505/check.sh:52 | z-nile/go/internal/cmd/guardutil/models.go:1554 |
| f0505:AC3: `./zn dispatch` honors `fallthrough` and fallback lists on quota, skips non-quota failures, and records each attempt's own `ZN_ACTOR` and history. | .trackers/z-nile/issues/active/f0505/f0505.md:108 | .trackers/z-nile/issues/active/f0505/check.sh:53 | z-nile/go/internal/cmd/guardutil/models.go:2348 |
| f0505:AC4: `./zn idea` shares `fallthrough` and fallback lists through `guardutil.FallbackSpecsAt`. | .trackers/z-nile/issues/active/f0505/f0505.md:109 | .trackers/z-nile/issues/active/f0505/check.sh:54 | z-nile/go/internal/cmd/guardutil/models.go:2312 |
| f0505:AC5: `zz-rules` documents `fallthrough` and fallback lists, and Go hygiene and affected package tests pass. | .trackers/z-nile/issues/active/f0505/f0505.md:110 | .trackers/z-nile/issues/active/f0505/check.sh:55 | z-nile/go/internal/cmd/guardutil/guardutil_test.go:498 |
| f0505:AC6: none | .trackers/z-nile/issues/active/f0505/f0505.md:202 | .trackers/z-nile/issues/active/f0505/check.sh:55 | z-nile/go/internal/cmd/guardutil/models.go:2312 |
| f0505:AC7: none | .trackers/z-nile/issues/active/f0505/f0505.md:205 | .trackers/z-nile/issues/active/f0505/check.sh:55 | z-nile/go/internal/cmd/guardutil/models.go:2312 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/dispatch/run_test.go | f0505:S3, f0505:AC3 |
| z-nile/go/internal/cmd/guardutil/guardutil_test.go | f0505:AC1, f0505:AC2, f0505:AC5 |
| z-nile/go/internal/cmd/guardutil/models.go | f0505:P1, f0505:S1, f0505:S2, f0505:S3, f0505:S4, f0505:AC1, f0505:AC2, f0505:AC3, f0505:AC4 |
| z-nile/go/internal/cmd/idea/idea_test.go | f0505:AC4 |
