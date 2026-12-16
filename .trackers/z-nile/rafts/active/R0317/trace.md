# Trace: R0317

Commit: fc3090cd8af5049879d610a571a8537f13035278

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0640:P1: The `[clis.grok]` entry in the models pin lists only the `light` activity, so grok has no `xlight` model even though `[clis.agent].xlight` already names one. | .trackers/z-nile/issues/active/c0640/c0640.md:30 (short note: Problem) | z-nile/tests/tooling/grok-xlight.spec.luau:17 ([clis.grok].xlight matches [clis.agent].xlight) | .models.toml:120 |
| c0640:S1: Add an `xlight` entry to `[clis.grok]` set to the same model as `[clis.agent].xlight`, update the grok comment to say its `xlight` matches agent's, and change the specs and fixtures that assert grok has only `light` (including c0474 pin-scope, which expects `xlight` to be nil) to expect the new entry. | .trackers/z-nile/issues/active/c0640/c0640.md:31 (short note: Change) | z-nile/tests/tooling/grok-xlight.spec.luau:17 ([clis.grok].xlight matches [clis.agent].xlight); the c0474 pin-scope and activities-caps override edits assert the same entry | .models.toml:120 |
| c0640:AC1: z-nile/tests/tooling/grok-xlight.spec.luau | .trackers/z-nile/issues/active/c0640/c0640.md:59 | z-nile/tests/tooling/grok-xlight.spec.luau:17 ([clis.grok].xlight matches [clis.agent].xlight) | .models.toml:120 |
| c0640:AC2: none | .trackers/z-nile/issues/active/c0640/c0640.md:62 (the "none" under Judged; not a criterion) | .trackers/z-nile/issues/active/c0640/check.sh:7 (vacuous: nothing tests a "none") | .models.toml:120 (vacuous) |
| c0640:AC3: none | .trackers/z-nile/issues/active/c0640/c0640.md:65 (the "none" under Observed; not a criterion) | .trackers/z-nile/issues/active/c0640/check.sh:7 (vacuous: nothing tests a "none") | .models.toml:120 (vacuous) |

## Source files

| file | claims |
|---|---|
| .models.toml | c0640:P1, c0640:S1, c0640:AC1 |
