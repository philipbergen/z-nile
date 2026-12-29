# Harvest

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: c0372 was prepped before c0734 landed, creating a direct collision on land.go:108 between sequestered c0372/acceptance/nomenclature_test.go:371 and promoted c0734/go_output_sweep_test.go; 17 non-alias literals fixed back to bare zn, land.go:108 escalated to owner
- final-review-001 F2 (erred zz-execute, upstream z-design): one-off: missed fanout_run.go/fanout.go, stateutil/render.go UsageText, and 4 land.go/staged.go warnings; all fixed in aecf4d0c5 while preserving scope.go:145 for c0324
- final-review-001 F3 (erred zz-execute): one-off: 14 residual non-done land/landing/landed phrases remained in z-idea, z-raft, zz-rules, SETUP.md, and z-nile/README.md; all updated in aecf4d0c5
- final-review-001 F4 (erred zz-execute): one-off: G4/D2 understated the six pre-existing stale-pin fixes in c0117/docs and c0522/new-status-close; corrected via G5/D3 and explainer.html hash refresh without mutating pushed G4
