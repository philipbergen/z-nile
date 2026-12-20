# Trace: R0375

Commit: 0dc4ff3ee8120f395571bf03f1e7bd3578cdef14

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0595:P1: z-nile/check.sh --full failed on e4dbda3565ba931633ed0ba2448b55f9f94471f0. The failing specs: z-nile/tests/acceptance/c0263/record.spec.luau, z-nile/tests/acceptance/c0266/docs.spec.luau. Their watch files already covered what landed, so the map is not what missed them: the change broke them. The net ran it with ZN_LUAU_SPECS=run: without it the gate reports z-nile's unchanged suite specs SKIP while they are suspended (origin/main:z-nile/settings.toml). | .trackers/z-nile/issues/active/d0595/d0595.md:41 | .trackers/z-nile/issues/active/d0595/check.sh:10 | none |
| d0595:S1: Each named spec passes again: the change that broke it is fixed, or the spec is rewritten to the behaviour that replaced what it pinned. | .trackers/z-nile/issues/active/d0595/d0595.md:61 | .trackers/z-nile/issues/active/d0595/check.sh:11 | none |
| d0595:AC1: `zz-test line 89` calls watch misses `watch-map-miss` chores (d0694) with no `watch-miss defect` or `and a defect issue.`, line 91 keeps its `c0266` pin, and `c0263/record.spec.luau` stays absent (note G1 on the auto-generated `--full` line). | .trackers/z-nile/issues/active/d0595/d0595.md:62 | .trackers/z-nile/issues/active/d0595/check.sh:10 | none |
| d0595:AC2: `z-nile/tests/acceptance/c0266/docs.spec.luau` passes with `ZN_LUAU_SPECS=run`. | .trackers/z-nile/issues/active/d0595/d0595.md:47 | .trackers/z-nile/issues/active/d0595/check.sh:11 | none |

## Source files

| file | claims |
|---|---|
