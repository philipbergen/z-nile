# Trace: R0568

Commit: 2a9fb80221c00002c91d877dc1cfb587c3685b39

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0821:P1: f0745 updates the Grand Plan status band order from f0755's 4-band order (`Blocked -> Blocking -> Running -> Most Recent -> Done`) to the owner-ruled 6-band order (`Running -> Blocked -> Blocking -> Ready -> Most Recent -> Done`). | .trackers/z-nile/issues/active/c0821/c0821.md:52 | .trackers/z-nile/issues/active/c0821/check.sh:75 (TestAC1_AcceptsFiveAndSixBandModes) | z-nile/tests/acceptance/f0755/grand_plan_test.go:117 |
| c0821:S1: Narrow `z-nile/tests/acceptance/f0755/grand_plan_test.go` (once promoted) to accept both the 4-band order and the 6-band order (`Running -> Blocked -> Blocking -> Ready -> Most Recent -> Done`). | .trackers/z-nile/issues/active/c0821/c0821.md:52 | .trackers/z-nile/issues/active/c0821/check.sh:75 (TestAC1_AcceptsFiveAndSixBandModes) | z-nile/tests/acceptance/f0755/grand_plan_test.go:130 |
| c0821:S2: Overrides: `z-nile/tests/acceptance/f0755/grand_plan_test.go` (c0821) | .trackers/z-nile/issues/active/c0821/c0821.md:174 | .trackers/z-nile/issues/active/c0821/check.sh:79 (TestAC3_NoProdChangesAndKeptTests) | z-nile/tests/acceptance/f0755/grand_plan_test.go:61 |
| c0821:AC1: grand_plan_test.go AC1 accepts both f0755 5-band mode (with R.god.PLACEMENTS pinned) and 6-band mode when data-gp-section="ready" is present (without locking R.god.PLACEMENTS internals) | .trackers/z-nile/issues/active/c0821/c0821.md:52 | .trackers/z-nile/issues/active/c0821/check.sh:75 (TestAC1_AcceptsFiveAndSixBandModes) | z-nile/tests/acceptance/f0755/grand_plan_test.go:130 |
| c0821:AC2: grand_plan_test.go AC1 fails closed on out-of-order bands, unknown section names, misplaced Done divider, duplicate or missing tributaries, terminal-only leaks, inverted done order, and invalid 5-band R.god.PLACEMENTS | .trackers/z-nile/issues/active/c0821/c0821.md:124 | .trackers/z-nile/issues/active/c0821/check.sh:77 (TestAC2_RejectsInvalidBandOrderAndInvariants) | z-nile/tests/acceptance/f0755/grand_plan_test.go:122 |
| c0821:AC3: only grand_plan_test.go TestAC1 changes, TestAC2 through TestAC4 remain present, and z-nile/app, z-nile/go, and done/f0755/check.sh are untouched | .trackers/z-nile/issues/active/c0821/c0821.md:128 | .trackers/z-nile/issues/active/c0821/check.sh:79 (TestAC3_NoProdChangesAndKeptTests) | z-nile/tests/acceptance/f0755/grand_plan_test.go:185 |
| c0821:AC4: narrowed f0755/grand_plan_test.go passes all four tests on unchanged z-nile/app | .trackers/z-nile/issues/active/c0821/c0821.md:131 | .trackers/z-nile/issues/active/c0821/check.sh:81 (run_f0755_suite) | z-nile/tests/acceptance/f0755/grand_plan_test.go:61 |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/f0755/grand_plan_test.go | c0821:P1, c0821:S1, c0821:S2, c0821:AC1, c0821:AC2, c0821:AC3, c0821:AC4 |
