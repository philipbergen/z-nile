# Harvest: R0350

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: sequestered acceptance fixture had 7 bugs repaired in earlier commits (04b5627e40, 4c3c5e4225, e6327b0c91); escalated for human ruling
- final-review-001 F2 (erred zz-execute, upstream z-design): one-off: movedNothing ran before nextRaft on z-run ok with nil PR; fixed with targeted guard and unit tests
- final-review-001 F3 (erred zz-execute, upstream z-design): one-off: permanent Go unit tests and trackerfmt/rounds.go Touched modules line added in b98099252
- final-review-001 F4 (erred zz-execute): one-off: added empty-members fail-closed guard and removed duplicate PartsOf/ApprovalStanding calls in raftFinish
- final-review-002 F1 (erred zz-execute, upstream z-design): one-off: re-raised sequestration finding routed to Open to the human at settling round 2 for explicit ruling on the 7 fixture fixes in finish_status_test.go
