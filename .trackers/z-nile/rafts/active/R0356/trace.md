# Trace: R0356

Commit: bd454a3bffb88946d3ab45a2a82226743b1a303a

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0699:P1: Assign tributary: lines to all past done rafts and loose issues to retire the earlier-work bucket | .trackers/z-nile/issues/active/c0699/c0699.md:30 | .trackers/z-nile/issues/active/c0699/check.sh:10; .trackers/z-nile/issues/active/c0699/check.sh:13 | none |
| c0699:AC1: all 116 past done rafts and 6 loose done issues carry a single valid non-empty tributary | .trackers/z-nile/issues/active/c0699/c0699.md:34 | .trackers/z-nile/issues/active/c0699/check.sh:10 (runs past-tributaries.spec.luau: all 4 AC1 cases) | none |
| c0699:AC2: earlier-work fallback bucket is empty | .trackers/z-nile/issues/active/c0699/c0699.md:28 | .trackers/z-nile/issues/active/c0699/check.sh:13 | none |
| c0699:AC3: zn audit exits 0 with 0 errors | .trackers/z-nile/issues/active/c0699/c0699.md:36 | .trackers/z-nile/issues/active/c0699/check.sh:16 | none |
| c0699:AC4: tributaries.toml files keep only the listed tributary names | .trackers/z-nile/issues/active/c0699/c0699.md:39 | .trackers/z-nile/issues/active/c0699/check.sh:19 | none |
| c0699:AC5: none | .trackers/z-nile/issues/active/c0699/c0699.md:361 (vacuous: Judged section is "none") | .trackers/z-nile/issues/active/c0699/check.sh:45 (vacuous: no Judged criterion to test; finish line cited for mechanical trace check) | none |
| c0699:AC6: none | .trackers/z-nile/issues/active/c0699/c0699.md:364 (vacuous: Observed section is "none") | .trackers/z-nile/issues/active/c0699/check.sh:45 (vacuous: no Observed criterion to test; finish line cited for mechanical trace check) | none |

## Source files

| file | claims |
|---|---|
