# Trace: R0573

Commit: 1d3dcc57e4611caeb23d39377d0df1247003a197

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0827:P1: Narrow c0821 band_order_narrow_test.go GV_PLACEMENTS check so f0745 can update to the 6-band order |  |  |  |
| c0827:AC1: band_order_narrow_test.go TestAC1 passes on both 5-band and 6-band f0745-style apps and fails closed when the Object.freeze GV_PLACEMENTS declaration is missing or duplicated |  |  |  |
| c0827:AC2: band_order_narrow_test.go TestAC2 passes all 8 negative subtests (including 5-band wrong R.god.PLACEMENTS) on both 5-band and 6-band f0745-style apps |  |  |  |
| c0827:AC3: c0821 TestAC3 and all four f0755 grand_plan_test.go tests stay green, and only band_order_narrow_test.go changes (no edits to z-nile/app, z-nile/go, or f0755) |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/c0821/band_order_narrow_test.go |  |
