# Trace: R0433

Commit: 68f44dc111ed24a265e152b2b53157b48f68ff59

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0505:P1: `./zn dispatch` currently stops and fails whenever a CLI hits quota, with no `.models.toml` configuration to opt into automatic fallthrough or specify an ordered fallback list. |  |  |  |
| f0505:S1: Add a global boolean switch in `[dispatch]` to enable or disable automatic quota fallthrough, defaulting to off when unset even if a fallback list is configured. |  |  |  |
| f0505:S2: Add an ordered list of fallback CLIs/models configurable globally in `[dispatch]` and overridable per activity in `[activities.*]`, where an activity's list replaces the global list. |  |  |  |
| f0505:S3: When fallthrough is disabled or the effective fallback list is empty or exhausted, `./zn dispatch` stops and fails on quota as it currently does. |  |  |  |
| f0505:S4: When fallthrough is enabled, `./zn dispatch` tries each CLI/model in the effective fallback list in order on quota failure and records each attempt's own actor and spend. |  |  |  |
| f0505:AC1: `dispatch.fallthrough` defaults to `true` when unset, disables all fallback when `false`, stacks across layers, and refuses invalid values. |  |  |  |
| f0505:AC2: `dispatch.fallbacks` and `activities.<act>.fallbacks` validate CLI lists, stack cleanly, replace global lists, support empty `[]`, preserve alias/rotation/review rules, and leave legacy roles unchanged. |  |  |  |
| f0505:AC3: `./zn dispatch` honors `fallthrough` and fallback lists on quota, skips non-quota failures, and records each attempt's own `ZN_ACTOR` and history. |  |  |  |
| f0505:AC4: `./zn idea` shares `fallthrough` and fallback lists through `guardutil.FallbackSpecsAt`. |  |  |  |
| f0505:AC5: `zz-rules` documents `fallthrough` and fallback lists, and Go hygiene and affected package tests pass. |  |  |  |
| f0505:AC6: none |  |  |  |
| f0505:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/dispatch/run_test.go |  |
| z-nile/go/internal/cmd/guardutil/guardutil_test.go |  |
| z-nile/go/internal/cmd/guardutil/models.go |  |
| z-nile/go/internal/cmd/idea/idea_test.go |  |
