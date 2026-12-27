# Trace: R0537

Commit: 1391865508fc9a4feb5f6ad33ec3cdfb13311cc6

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0806:P1: Allow optional offers key in [clis.agy] in c0494 lineup-invariants.spec.luau and update f0661 digest pin | .trackers/z-nile/issues/active/c0806/c0806.md:38 | .trackers/z-nile/issues/active/c0806/check.sh:34, .trackers/z-nile/issues/active/c0806/check.sh:38 (AC1 Go driver check and AC3 Luau run of c0494/lineup-invariants and unmodified f0661/narrowed) | none |
| c0806:AC1: `agy-config` in `z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau` accepts `[clis.agy]` with a valid optional `offers = [...]` list alongside all five required keys (`heavy`, `light`, `review`, `ultra`, `xlight`), and still accepts `[clis.agy]` without `offers`. | .trackers/z-nile/issues/active/c0806/c0806.md:39 | .trackers/z-nile/issues/active/c0806/check.sh:34 (runs TestC0806AC1_AgyConfigAcceptsOptionalOffers) | none |
| c0806:AC2: `agy-config` in `z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau` still fails when a required key (`ultra`) is missing (with `offers` present) and fails when an unknown key is present in `[clis.agy]`. | .trackers/z-nile/issues/active/c0806/c0806.md:57 | .trackers/z-nile/issues/active/c0806/check.sh:36 (runs TestC0806AC2_AgyConfigRejectsMissingRequiredOrUnknownKey) | none |
| c0806:AC3: `z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau` and unmodified `z-nile/tests/acceptance/f0661/narrowed.spec.luau` both pass under `env ZN_LUAU_SPECS=run lune run tests/run`. | .trackers/z-nile/issues/active/c0806/c0806.md:55 | .trackers/z-nile/issues/active/c0806/check.sh:38 (runs c0494/lineup-invariants and unmodified f0661/narrowed under ZN_LUAU_SPECS=run) | none |
| c0806:AC4: None. | .trackers/z-nile/issues/active/c0806/c0806.md:130 (not a criterion; derived from Judged None.) | .trackers/z-nile/issues/active/c0806/check.sh:34 (not a criterion; no judged criteria exist) | none |
| c0806:AC5: None. | .trackers/z-nile/issues/active/c0806/c0806.md:133 (not a criterion; derived from Observed None.) | .trackers/z-nile/issues/active/c0806/check.sh:34 (not a criterion; no observed criteria exist) | none |

## Source files

| file | claims |
|---|---|

Changed promoted spec (not listed as a source file by `zn trace`): `z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau` (line 512; serves `c0806:P1`, `c0806:AC1`, `c0806:AC2`, `c0806:AC3`).
